package mediahttp

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
)

type Handler struct {
	service    *media.Service
	library    *media.Library
	auth, csrf gin.HandlerFunc
	authz      rbachttp.Authorizer
}

func New(s *media.Service, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *Handler {
	return &Handler{service: s, auth: auth, csrf: csrf, authz: authz}
}
func (h *Handler) WithLibrary(l *media.Library) *Handler { h.library = l; return h }
func (h *Handler) Register(api *gin.RouterGroup) {
	h.RegisterLibrary(api)
	api.POST("/media", func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, h.auth, h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaUpload), h.upload)
}
func (h *Handler) upload(c *gin.Context) {
	if c.Request.ContentLength > media.MaxRequestBytes {
		httpapi.Fail(c, media.Validation())
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, media.MaxRequestBytes)
	reader, e := c.Request.MultipartReader()
	if e != nil {
		httpapi.Fail(c, media.Validation())
		return
	}
	part, e := reader.NextPart()
	if e != nil || part.FormName() != "file" || part.FileName() == "" {
		httpapi.Fail(c, media.Validation())
		return
	}
	m, e := h.service.Upload(c.Request.Context(), part.FileName(), part.Header.Get("Content-Type"), part, func() error {
		// NextPart must encounter the final boundary; fields and second files fail.
		_, err := reader.NextPart()
		if err != io.EOF {
			return media.Validation()
		}
		_, err = io.Copy(io.Discard, c.Request.Body)
		return err
	})
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusCreated, m)
}
