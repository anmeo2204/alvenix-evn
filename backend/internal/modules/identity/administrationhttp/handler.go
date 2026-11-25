// Package administrationhttp adapts the dedicated user-administration contract.
package administrationhttp

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

type Handler struct {
	service    *identity.AdministrationService
	auth, csrf gin.HandlerFunc
	authz      rbachttp.Authorizer
}

func New(service *identity.AdministrationService, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *Handler {
	return &Handler{service, auth, csrf, authz}
}
func (h *Handler) Register(api *gin.RouterGroup) {
	users := api.Group("/users", func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, h.auth)
	users.GET("", rbachttp.RequirePermission(h.authz, rbac.UsersRead), h.list)
	users.GET("/:id", rbachttp.RequirePermission(h.authz, rbac.UsersRead), h.detail)
	users.POST("", h.csrf, rbachttp.RequirePermission(h.authz, rbac.UsersManage), h.create)
	users.PATCH("/:id", h.csrf, h.patchPermission, h.patch)
	users.PUT("/:id/password", h.csrf, rbachttp.RequirePermission(h.authz, rbac.UsersCredentialsManage), h.password)
	users.DELETE("/:id/sessions", h.csrf, rbachttp.RequirePermission(h.authz, rbac.UsersCredentialsManage), h.revoke)
}
func (h *Handler) allowed(c *gin.Context, p rbac.Permission) bool {
	principal, ok := identity.PrincipalFromContext(c.Request.Context())
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return false
	}
	allowed, err := h.authz.HasPermission(c.Request.Context(), principal.User.ID, p)
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Internal, "", err))
		return false
	}
	if !allowed {
		httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
		return false
	}
	return true
}
func (h *Handler) patchPermission(c *gin.Context) {
	p, ok := identity.PrincipalFromContext(c.Request.Context())
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return
	}
	for _, permission := range []rbac.Permission{rbac.UsersManage, rbac.UsersCredentialsManage} {
		allowed, err := h.authz.HasPermission(c.Request.Context(), p.User.ID, permission)
		if err != nil {
			httpapi.Fail(c, apperror.New(apperror.Internal, "", err))
			return
		}
		if allowed {
			c.Next()
			return
		}
	}
	httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
}
func invalid(field, code string) error {
	e := apperror.New(apperror.Validation, "", nil)
	e.Fields = []apperror.FieldError{{Field: field, Code: code}}
	return e
}
func body(c *gin.Context) (map[string]json.RawMessage, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var raw map[string]json.RawMessage
	err := httpapi.BindJSON(c, &raw)
	return raw, err
}
func text(raw map[string]json.RawMessage, key string) (string, error) {
	value, ok := raw[key]
	if !ok || string(value) == "null" {
		return "", invalid(key, "required")
	}
	var out string
	if json.Unmarshal(value, &out) != nil {
		return "", invalid(key, "type")
	}
	return out, nil
}
func (h *Handler) list(c *gin.Context) {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		httpapi.Fail(c, invalid("query", "format"))
		return
	}
	q, err := identity.ParseUserQuery(values)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	out, err := h.service.List(c.Request.Context(), q)
	respond(c, 200, out, err)
}
func (h *Handler) detail(c *gin.Context) {
	out, err := h.service.Detail(c.Request.Context(), c.Param("id"))
	respond(c, 200, out, err)
}
func (h *Handler) create(c *gin.Context) {
	raw, err := body(c)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	email, err := text(raw, "email")
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	password, err := text(raw, "password")
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	out, err := h.service.Create(c.Request.Context(), email, password)
	respond(c, 201, out, err)
}
func (h *Handler) patch(c *gin.Context) {
	raw, err := body(c)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	var in identity.UserPatch
	// Check permissions for all supplied fields before validating ID or values.
	if _, ok := raw["email"]; ok && !h.allowed(c, rbac.UsersCredentialsManage) {
		return
	}
	if _, ok := raw["active"]; ok && !h.allowed(c, rbac.UsersManage) {
		return
	}
	if _, ok := raw["email"]; ok {
		value, err := text(raw, "email")
		if err != nil {
			httpapi.Fail(c, err)
			return
		}
		in.Email = &value
	}
	if value, ok := raw["active"]; ok {
		var active bool
		if string(value) == "null" || json.Unmarshal(value, &active) != nil {
			httpapi.Fail(c, invalid("active", "boolean"))
			return
		}
		in.Active = &active
	}
	out, err := h.service.Patch(c.Request.Context(), c.Param("id"), in)
	respond(c, 200, out, err)
}
func (h *Handler) password(c *gin.Context) {
	raw, err := body(c)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	password, err := text(raw, "password")
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	err = h.service.Password(c.Request.Context(), c.Param("id"), password)
	respond(c, 204, nil, err)
}
func (h *Handler) revoke(c *gin.Context) {
	err := h.service.Revoke(c.Request.Context(), c.Param("id"))
	respond(c, 204, nil, err)
}
func respond(c *gin.Context, status int, out any, err error) {
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, status, out)
}
