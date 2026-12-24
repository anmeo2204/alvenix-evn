package mediahttp

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
)

func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }
func (h *Handler) RegisterLibrary(api *gin.RouterGroup) {
	if h.library == nil {
		return
	}
	list := rbachttp.RequirePermission(h.authz, rbac.MediaList)
	read := rbachttp.RequirePermission(h.authz, rbac.MediaRead)
	update := rbachttp.RequirePermission(h.authz, rbac.MediaUpdate)
	publish := rbachttp.RequirePermission(h.authz, rbac.MediaPublish)
	g := api.Group("/media", noStore, h.auth)
	restore := rbachttp.RequirePermission(h.authz, rbac.MediaRestore)
	g.GET("", list, h.listMedia)
	g.GET("/deleted", restore, h.listDeleted)
	g.GET("/:id", read, h.getMedia)
	g.PATCH("/:id", h.csrf, update, h.patchMedia)
	g.DELETE("/:id", h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaDelete), h.deleteMedia)
	g.DELETE("/:id/purge", h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaPurge), h.purgeMedia)
	g.POST("/:id/restore", h.csrf, restore, h.restoreMedia)
	g.GET("/:id/variants", read, h.listVariants)
	g.POST("/:id/publish", h.csrf, publish, h.visibility(true))
	g.POST("/:id/unpublish", h.csrf, publish, h.visibility(false))
	g.GET("/:id/file", read, h.deliver(false))
	g.GET("/:id/variants/:variant", read, h.deliver(false))
	f := api.Group("/media/folders", noStore, h.auth)
	f.GET("", rbachttp.RequirePermission(h.authz, rbac.MediaFoldersList), h.folders)
	f.POST("", h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaFoldersCreate), h.saveFolder)
	f.PATCH("/:id", h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaFoldersUpdate), h.saveFolder)
	f.DELETE("/:id", h.csrf, rbachttp.RequirePermission(h.authz, rbac.MediaFoldersDelete), h.deleteFolder)
	api.GET("/public/media/:id/file", noStore, h.deliver(true))
	api.GET("/public/media/:id/variants/:variant", noStore, h.deliver(true))
}
func respond(c *gin.Context, status int, v any, e error) {
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, status, v)
}
func pageParams(c *gin.Context) (page, perPage int, ok bool) {
	for key, dst := range map[string]*int{"page": &page, "per_page": &perPage} {
		if raw, ok := c.GetQuery(key); ok {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 {
				httpapi.Fail(c, media.Validation())
				return 0, 0, false
			}
			*dst = n
		}
	}
	return page, perPage, true
}
func (h *Handler) listMedia(c *gin.Context) {
	f := media.Filter{}
	var ok bool
	if f.Page, f.PerPage, ok = pageParams(c); !ok {
		return
	}
	if v, ok := c.GetQuery("folder_id"); ok {
		f.FolderID = &v
	}
	f.Kind = c.Query("kind")
	f.Status = c.Query("status")
	v, e := h.library.List(c.Request.Context(), f)
	respond(c, 200, v, e)
}
func (h *Handler) getMedia(c *gin.Context) {
	v, e := h.library.Get(c.Request.Context(), c.Param("id"))
	respond(c, 200, v, e)
}
func patchBody(c *gin.Context, parentKey string) (*string, bool, *string, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var raw map[string]json.RawMessage
	if e := httpapi.BindJSON(c, &raw); e != nil {
		return nil, false, nil, e
	}
	if raw == nil {
		return nil, false, nil, media.Validation()
	}
	for k := range raw {
		if k != "name" && k != parentKey {
			return nil, false, nil, media.Validation()
		}
	}
	var name, parent *string
	if b, ok := raw["name"]; ok {
		var n string
		if string(b) == "null" || json.Unmarshal(b, &n) != nil {
			return nil, false, nil, media.Validation()
		}
		name = &n
	}
	b, set := raw[parentKey]
	if set && string(b) != "null" {
		var p string
		if json.Unmarshal(b, &p) != nil {
			return nil, false, nil, media.Validation()
		}
		parent = &p
	}
	return name, set, parent, nil
}
func (h *Handler) patchMedia(c *gin.Context) {
	n, set, p, e := patchBody(c, "folder_id")
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	v, e := h.library.Update(c.Request.Context(), c.Param("id"), media.Patch{Name: n, FolderSet: set, FolderID: p})
	respond(c, 200, v, e)
}
func (h *Handler) visibility(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, e := h.library.Visibility(c.Request.Context(), c.Param("id"), public)
		respond(c, 200, v, e)
	}
}
func (h *Handler) folders(c *gin.Context) {
	v, e := h.library.Folders(c.Request.Context())
	respond(c, 200, v, e)
}
func (h *Handler) saveFolder(c *gin.Context) {
	n, set, p, e := patchBody(c, "parent_id")
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	v, e := h.library.SaveFolder(c.Request.Context(), c.Param("id"), media.FolderPatch{Name: n, ParentSet: set, ParentID: p})
	status := 200
	if c.Param("id") == "" {
		status = 201
	}
	respond(c, status, v, e)
}
func (h *Handler) deleteFolder(c *gin.Context) {
	if e := h.library.DeleteFolder(c.Request.Context(), c.Param("id")); e != nil {
		httpapi.Fail(c, e)
		return
	}
	c.Status(204)
}
func (h *Handler) deliver(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), media.OperationTimeout)
		defer cancel()
		m, r, e := h.library.Open(ctx, c.Param("id"), c.Param("variant"), public)
		if e != nil {
			httpapi.Fail(c, e)
			return
		}
		defer r.Close()
		switch m.MIME {
		case "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "text/plain", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		default:
			httpapi.Fail(c, media.Validation())
			return
		}
		disposition := "inline"
		if m.Kind != "image" {
			disposition = "attachment"
		}
		c.Header("Content-Type", m.MIME)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": m.Name}))
		c.Header("Content-Length", strconv.FormatInt(m.Bytes, 10))
		c.Status(200)
		_, _ = io.Copy(c.Writer, io.LimitReader(&cancelReader{ctx, r}, m.Bytes))
	}
}

type cancelReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *cancelReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}

func (h *Handler) deleteMedia(c *gin.Context) {
	if err := h.library.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) restoreMedia(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), media.OperationTimeout)
	defer cancel()
	v, e := h.library.Restore(ctx, c.Param("id"))
	respond(c, http.StatusOK, v, e)
}
func (h *Handler) listDeleted(c *gin.Context) {
	page, perPage, ok := pageParams(c)
	if !ok {
		return
	}
	v, e := h.library.ListDeleted(c.Request.Context(), page, perPage)
	respond(c, http.StatusOK, v, e)
}
func (h *Handler) purgeMedia(c *gin.Context) {
	if e := h.library.PurgeNow(c.Request.Context(), c.Param("id")); e != nil {
		httpapi.Fail(c, e)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) listVariants(c *gin.Context) {
	v, e := h.library.Variants(c.Request.Context(), c.Param("id"))
	respond(c, http.StatusOK, v, e)
}
