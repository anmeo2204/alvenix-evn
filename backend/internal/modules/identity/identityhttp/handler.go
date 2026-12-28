package identityhttp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const CookieName = "golang_core_session"

// PermissionProvider supplies live permissions at the HTTP boundary.
type PermissionProvider interface {
	EffectivePermissions(context.Context, string) ([]string, error)
}

type Handler struct {
	permissions PermissionProvider
	service     *identity.Service
	origin      string
	secure      bool
	limiter     *httpapi.Limiter
}

func New(service *identity.Service, origin string, secure bool, permissions PermissionProvider) *Handler {
	return &Handler{permissions: permissions, service: service, origin: originKey(origin, false), secure: secure, limiter: httpapi.NewLimiter(10000, 15*time.Minute)}
}
func (h *Handler) Register(api *gin.RouterGroup) {
	auth := api.Group("/auth")
	auth.POST("/login", h.Origin(), h.login)
	auth.GET("/me", h.Auth(), h.me)
	auth.PATCH("/me", h.Auth(), h.CSRF(), h.updateMe)
	auth.POST("/logout", h.Auth(), h.CSRF(), h.logout)
	auth.PUT("/me/avatar", h.Auth(), h.CSRF(), h.setAvatar)
	auth.DELETE("/me/avatar", h.Auth(), h.CSRF(), h.deleteAvatar)
	api.GET("/users/:id/avatar", h.Auth(), h.avatar)
	auth.POST("/password", h.Auth(), h.CSRF(), h.password)
}

// NoStore also covers auth errors from NoRoute/NoMethod.
func (h *Handler) NoStore(c *gin.Context) {
	if strings.HasPrefix(c.Request.URL.Path, "/api/v1/auth/") {
		c.Header("Cache-Control", "no-store")
	}
	c.Next()
}
func (h *Handler) login(c *gin.Context) {
	if !h.allow(c, "ip:"+c.ClientIP(), 20) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var input struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	email := identity.NormalizeEmail(input.Email)
	hash := sha256.Sum256([]byte(email))
	if !h.allow(c, "email:"+hex.EncodeToString(hash[:]), 5) {
		return
	}
	old, _ := c.Cookie(CookieName)
	session, token, err := h.service.Login(c.Request.Context(), email, input.Password, old)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	maxAge := int(math.Ceil(time.Until(session.ExpiresAt).Seconds()))
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(c.Writer, h.cookie(token, session.ExpiresAt, maxAge))
	httpapi.Success(c, 200, gin.H{"user": session.User, "csrf_token": session.CSRFToken})
}
func (h *Handler) allow(c *gin.Context, key string, limit int) bool {
	ok, wait := h.limiter.Allow(key, limit)
	if !ok {
		c.Header("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
		httpapi.Fail(c, apperror.New(apperror.RateLimited, "Too many login attempts", nil))
	}
	return ok
}

// Auth can protect future modules; use before CSRF on authenticated mutations.
func (h *Handler) Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(CookieName)
		principal, err := h.service.Authenticate(c.Request.Context(), token)
		if err != nil {
			httpapi.Fail(c, err)
			return
		}
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), principal))
		c.Next()
	}
}
func (h *Handler) me(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	if h.permissions == nil {
		httpapi.Fail(c, errors.New("permission provider is required"))
		return
	}
	permissions, err := h.permissions.EffectivePermissions(c.Request.Context(), p.User.ID)
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Internal, "", err))
		return
	}
	developer := false
	// Optional: lets the admin unlock the protected permissions only for developer.
	if d, ok := h.permissions.(interface {
		IsDeveloper(context.Context, string) (bool, error)
	}); ok {
		if developer, err = d.IsDeveloper(c.Request.Context(), p.User.ID); err != nil {
			httpapi.Fail(c, apperror.New(apperror.Internal, "", err))
			return
		}
	}
	httpapi.Success(c, 200, gin.H{"user": p.User, "csrf_token": p.CSRFToken, "permissions": permissions, "is_developer": developer})
}
func (h *Handler) updateMe(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var input struct {
		DisplayName *string `json:"display_name" binding:"required"`
	}
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	user, err := h.service.UpdateProfile(c.Request.Context(), p, *input.DisplayName)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, 200, gin.H{"user": user})
}
func (h *Handler) setAvatar(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	invalid := func(cause error) error {
		return apperror.New(apperror.Validation, "Avatar must be a jpeg, png or webp image up to 1 MB and 4096x4096 pixels", cause)
	}
	// Multipart field "file", like the media upload; the extra 64 KiB covers the part headers.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, identity.MaxAvatarBytes+64<<10)
	header, err := c.FormFile("file")
	if err != nil || header.Size > identity.MaxAvatarBytes {
		httpapi.Fail(c, invalid(err))
		return
	}
	file, err := header.Open()
	if err != nil {
		httpapi.Fail(c, invalid(err))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, identity.MaxAvatarBytes+1))
	if err != nil {
		httpapi.Fail(c, invalid(err))
		return
	}
	if err := h.service.SetAvatar(c.Request.Context(), p, data); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, 204, nil)
}
func (h *Handler) deleteAvatar(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	if err := h.service.DeleteAvatar(c.Request.Context(), p); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, 204, nil)
}

// avatar serves any user's picture to signed-in users; the client's ?v=<avatar_version> busts the cache.
func (h *Handler) avatar(c *gin.Context) {
	id, err := identity.AdministrationID(c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	a, err := h.service.Avatar(c.Request.Context(), id)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(http.StatusOK, a.MIME, a.Data)
}
func (h *Handler) password(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	if !h.allow(c, "pw:"+p.User.ID, 5) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var input struct {
		Current string `json:"current_password" binding:"required"`
		New     string `json:"new_password" binding:"required"`
	}
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), p, input.Current, input.New); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, 204, nil)
}
func (h *Handler) logout(c *gin.Context) {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	if err := h.service.Logout(c.Request.Context(), p); err != nil {
		httpapi.Fail(c, err)
		return
	}
	http.SetCookie(c.Writer, h.cookie("", time.Unix(1, 0).UTC(), -1))
	httpapi.Success(c, 204, nil)
}
func (h *Handler) cookie(value string, expires time.Time, maxAge int) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: maxAge}
}

// Origin uses only the configured APP_ORIGIN, never Host or forwarding headers.
// Referer is accepted only when Origin is entirely absent.
func (h *Handler) Origin() gin.HandlerFunc {
	return func(c *gin.Context) {
		origins, exists := c.Request.Header["Origin"]
		source := ""
		if exists {
			if len(origins) == 1 {
				source = originKey(origins[0], false)
			}
		} else if refs := c.Request.Header.Values("Referer"); len(refs) == 1 {
			source = originKey(refs[0], true)
		}
		if source == "" || h.origin == "" || source != h.origin {
			httpapi.Fail(c, apperror.New(apperror.Forbidden, "Origin not allowed", nil))
			return
		}
		c.Next()
	}
}

// CSRF is reusable on future authenticated mutation routes. Safe HTTP methods
// are exempt; every unsafe method requires both same-origin and session token.
func (h *Handler) CSRF() gin.HandlerFunc {
	origin := h.Origin()
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		p, ok := identity.PrincipalFromContext(c.Request.Context())
		tokens := c.Request.Header.Values("X-CSRF-Token")
		if !ok || len(tokens) != 1 || len(p.CSRFToken) != 43 || len(tokens[0]) != 43 || subtle.ConstantTimeCompare([]byte(tokens[0]), []byte(p.CSRFToken)) != 1 {
			httpapi.Fail(c, apperror.New(apperror.Forbidden, "CSRF validation failed", nil))
			return
		}
		origin(c)
	}
}
func originKey(raw string, referer bool) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if !referer && (u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery) {
		return ""
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + strconv.Itoa(n)
}
