package taxonomyhttp

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

type TagHandler struct {
	service *taxonomy.TagService
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
	authz   rbachttp.Authorizer
}

// NewTagHandler takes the session middleware from cmd/api: auth is Auth(),
// csrf is CSRF(). authz decides the tags.* permissions and is normally an
// *rbac.AuthorizationService.
func NewTagHandler(service *taxonomy.TagService, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *TagHandler {
	return &TagHandler{service: service, auth: auth, csrf: csrf, authz: authz}
}

// Register mounts /tags. Reads run noStore, auth, RequirePermission, then the
// handler. POST, PATCH and DELETE run noStore, auth, csrf, RequirePermission,
// then the handler, so CSRF and Origin are checked before the authorizer is
// consulted and authorization runs before ID validation. Each
// RequirePermission is built here, so a permission outside the catalog panics
// at startup.
func (h *TagHandler) Register(api *gin.RouterGroup) {
	tags := api.Group("/tags", noStore, h.auth)
	tags.GET("", h.require(rbac.TagsRead), h.list)
	tags.GET("/:id", h.require(rbac.TagsRead), h.get)
	tags.POST("", h.csrf, h.require(rbac.TagsCreate), h.create)
	tags.PATCH("/:id", h.csrf, h.require(rbac.TagsUpdate), h.update)
	tags.DELETE("/:id", h.csrf, h.require(rbac.TagsDelete), h.delete)
}

func (h *TagHandler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.authz, p)
}

// tagRequest keeps each field's raw JSON so an absent key (nil), JSON null and
// a value stay distinguishable. id, timestamps and unknown keys are ignored by
// decoding.
type tagRequest struct {
	Name json.RawMessage `json:"name"`
	Slug json.RawMessage `json:"slug"`
}

type tagResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type tagListResponse struct {
	Items      []tagResponse `json:"items"`
	Pagination pagination    `json:"pagination"`
}

func presentTag(t taxonomy.Tag) tagResponse {
	return tagResponse{
		ID: t.ID, Name: t.Name, Slug: t.Slug,
		CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
	}
}

func (h *TagHandler) create(c *gin.Context) {
	// An oversized body makes BindJSON fail with a 400 validation error.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input tagRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	// An absent or null name or slug becomes "", which the service reports as
	// required.
	var fields []apperror.FieldError
	name := optionalNullable("name", input.Name, &fields)
	slug := optionalNullable("slug", input.Slug, &fields)
	if len(fields) > 0 {
		httpapi.Fail(c, validation(fields))
		return
	}
	created, err := h.service.Create(c.Request.Context(), taxonomy.TagInput{Name: name, Slug: slug})
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, presentTag(created))
}

func (h *TagHandler) update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input tagRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	var fields []apperror.FieldError
	in := taxonomy.TagUpdate{
		Name: optionalString("name", input.Name, &fields),
		Slug: optionalString("slug", input.Slug, &fields),
	}
	if len(fields) > 0 {
		httpapi.Fail(c, validation(fields))
		return
	}
	updated, err := h.service.Update(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentTag(updated))
}

func (h *TagHandler) delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}

func (h *TagHandler) get(c *gin.Context) {
	found, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentTag(found))
}

func (h *TagHandler) list(c *gin.Context) {
	page, perPage, err := parsePageQuery(c.Request.URL.Query())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	result, err := h.service.List(c.Request.Context(), page, perPage)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	items := make([]tagResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, presentTag(item))
	}
	httpapi.Success(c, http.StatusOK, tagListResponse{
		Items:      items,
		Pagination: pagination{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages},
	})
}
