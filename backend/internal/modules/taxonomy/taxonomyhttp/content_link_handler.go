package taxonomyhttp

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

// contentIDPattern is the :id rule of the service, applied here only so a
// malformed :id is reported before the body is read.
var contentIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ContentLinkHandler serves the categories and tags of one content entry under
// /contents/:id. It shares the /contents prefix with the Content handler; the
// wildcard is spelled :id in both so Gin accepts the two registrars.
type ContentLinkHandler struct {
	service *taxonomy.ContentLinkService
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
	authz   rbachttp.Authorizer
}

// NewContentLinkHandler takes the session middleware from cmd/api: auth is
// Auth(), csrf is CSRF(). authz decides the content.* permissions and is
// normally an *rbac.AuthorizationService.
func NewContentLinkHandler(service *taxonomy.ContentLinkService, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *ContentLinkHandler {
	return &ContentLinkHandler{service: service, auth: auth, csrf: csrf, authz: authz}
}

// Register mounts the four link routes. Reads run noStore, auth,
// RequirePermission(content.read), then the handler. PUT runs noStore, auth,
// csrf, RequirePermission(content.update), then the handler, so CSRF and
// Origin are checked before the authorizer is consulted and authorization runs
// before ID validation. Reading the links needs only content.read, not
// categories.read or tags.read. Each RequirePermission is built here, so a
// permission outside the catalog panics at startup.
func (h *ContentLinkHandler) Register(api *gin.RouterGroup) {
	contents := api.Group("/contents", noStore, h.auth)
	contents.GET("/:id/categories", h.require(rbac.ContentRead), h.categories)
	contents.PUT("/:id/categories", h.csrf, h.require(rbac.ContentUpdate), h.setCategories)
	contents.GET("/:id/tags", h.require(rbac.ContentRead), h.tags)
	contents.PUT("/:id/tags", h.csrf, h.require(rbac.ContentUpdate), h.setTags)
}

func (h *ContentLinkHandler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.authz, p)
}

// linkRequest keeps the raw JSON of each list so an absent key (nil), JSON null
// and a value stay distinguishable. Unknown keys are ignored by decoding.
type linkRequest struct {
	Categories json.RawMessage `json:"categories"`
	Tags       json.RawMessage `json:"tags"`
}

func (h *ContentLinkHandler) categories(c *gin.Context) {
	found, err := h.service.Categories(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentCategories(found))
}

func (h *ContentLinkHandler) tags(c *gin.Context) {
	found, err := h.service.Tags(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentTags(found))
}

func (h *ContentLinkHandler) setCategories(c *gin.Context) {
	ids, ok := readLinkIDs(c, "categories", func(r linkRequest) json.RawMessage { return r.Categories })
	if !ok {
		return
	}
	set, err := h.service.SetCategories(c.Request.Context(), c.Param("id"), ids)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentCategories(set))
}

func (h *ContentLinkHandler) setTags(c *gin.Context) {
	ids, ok := readLinkIDs(c, "tags", func(r linkRequest) json.RawMessage { return r.Tags })
	if !ok {
		return
	}
	set, err := h.service.SetTags(c.Request.Context(), c.Param("id"), ids)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentTags(set))
}

// readLinkIDs checks :id, then reads the body and returns the id list of the
// named field. On any failure it has already written the error response and
// returns false. An absent or null list is "required"; anything but an array
// of strings is "type". The rejected value is never echoed.
func readLinkIDs(c *gin.Context, field string, pick func(linkRequest) json.RawMessage) ([]string, bool) {
	fail := func(code string) ([]string, bool) {
		httpapi.Fail(c, validation([]apperror.FieldError{{Field: field, Code: code}}))
		return nil, false
	}
	if !contentIDPattern.MatchString(c.Param("id")) {
		httpapi.Fail(c, validation([]apperror.FieldError{{Field: "id", Code: "uuid"}}))
		return nil, false
	}
	// An oversized body makes BindJSON fail with a 400 validation error.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input linkRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return nil, false
	}
	raw := pick(input)
	if raw == nil || string(raw) == "null" {
		return fail("required")
	}
	var values []any
	if err := json.Unmarshal(raw, &values); err != nil {
		return fail("type")
	}
	ids := make([]string, 0, len(values))
	for _, v := range values {
		id, isString := v.(string)
		if !isString {
			return fail("type")
		}
		ids = append(ids, id)
	}
	return ids, true
}

func presentCategories(categories []taxonomy.Category) []categoryResponse {
	out := make([]categoryResponse, 0, len(categories))
	for _, category := range categories {
		out = append(out, presentCategory(category))
	}
	return out
}

func presentTags(tags []taxonomy.Tag) []tagResponse {
	out := make([]tagResponse, 0, len(tags))
	for _, tag := range tags {
		out = append(out, presentTag(tag))
	}
	return out
}
