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

type CategoryHandler struct {
	service *taxonomy.CategoryService
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
	authz   rbachttp.Authorizer
}

// NewCategoryHandler takes the session middleware from cmd/api: auth is
// Auth(), csrf is CSRF(). authz decides the categories.* permissions and is
// normally an *rbac.AuthorizationService.
func NewCategoryHandler(service *taxonomy.CategoryService, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *CategoryHandler {
	return &CategoryHandler{service: service, auth: auth, csrf: csrf, authz: authz}
}

// Register mounts /categories. Reads run noStore, auth, RequirePermission,
// then the handler. POST, PATCH and DELETE run noStore, auth, csrf,
// RequirePermission, then the handler, so CSRF and Origin are checked before
// the authorizer is consulted and authorization runs before ID validation.
// The static /tree route is registered before /:id. Each RequirePermission is
// built here, so a permission outside the catalog panics at startup.
func (h *CategoryHandler) Register(api *gin.RouterGroup) {
	categories := api.Group("/categories", noStore, h.auth)
	categories.GET("", h.require(rbac.CategoriesRead), h.list)
	categories.GET("/tree", h.require(rbac.CategoriesRead), h.tree)
	categories.GET("/:id", h.require(rbac.CategoriesRead), h.get)
	categories.POST("", h.csrf, h.require(rbac.CategoriesCreate), h.create)
	categories.PATCH("/:id", h.csrf, h.require(rbac.CategoriesUpdate), h.update)
	categories.POST("/:id/move", h.csrf, h.require(rbac.CategoriesReorder), h.move)
	categories.DELETE("/:id", h.csrf, h.require(rbac.CategoriesDelete), h.delete)
}

func (h *CategoryHandler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.authz, p)
}

// categoryRequest keeps each field's raw JSON so an absent key (nil), JSON
// null and a value stay distinguishable. id, timestamps and unknown keys are
// ignored by decoding.
type categoryRequest struct {
	Name     json.RawMessage `json:"name"`
	Slug     json.RawMessage `json:"slug"`
	ParentID json.RawMessage `json:"parent_id"`
}

type categoryResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	ParentID  *string   `json:"parent_id"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type categoryListResponse struct {
	Items      []categoryResponse `json:"items"`
	Pagination pagination         `json:"pagination"`
}

type categoryTreeNode struct {
	categoryResponse
	Children []*categoryTreeNode `json:"children"`
}

func presentCategory(c taxonomy.Category) categoryResponse {
	return categoryResponse{
		ID: c.ID, Name: c.Name, Slug: c.Slug, ParentID: c.ParentID, SortOrder: c.SortOrder,
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}
}

// presentTree converts the forest with an explicit stack, like the service
// builds it, so depth is not limited by the call stack.
func presentTree(roots []*taxonomy.CategoryNode) []*categoryTreeNode {
	type pair struct {
		from *taxonomy.CategoryNode
		to   *categoryTreeNode
	}
	convert := func(nodes []*taxonomy.CategoryNode, stack []pair) ([]*categoryTreeNode, []pair) {
		out := make([]*categoryTreeNode, len(nodes))
		for i, n := range nodes {
			out[i] = &categoryTreeNode{categoryResponse: presentCategory(n.Category)}
			stack = append(stack, pair{n, out[i]})
		}
		return out, stack
	}
	result, stack := convert(roots, nil)
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		p.to.Children, stack = convert(p.from.Children, stack)
	}
	return result
}

func (h *CategoryHandler) create(c *gin.Context) {
	// An oversized body makes BindJSON fail with a 400 validation error.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input categoryRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	// An absent or null name or slug becomes "", which the service reports as
	// required.
	var fields []apperror.FieldError
	name := optionalNullable("name", input.Name, &fields)
	slug := optionalNullable("slug", input.Slug, &fields)
	parent, _ := nullableString("parent_id", input.ParentID, &fields)
	if len(fields) > 0 {
		httpapi.Fail(c, validation(fields))
		return
	}
	created, err := h.service.Create(c.Request.Context(), taxonomy.CategoryInput{Name: name, Slug: slug, ParentID: parent})
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, presentCategory(created))
}

func (h *CategoryHandler) update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input categoryRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	var fields []apperror.FieldError
	parent, set := nullableString("parent_id", input.ParentID, &fields)
	in := taxonomy.CategoryUpdate{
		Name:   optionalString("name", input.Name, &fields),
		Slug:   optionalString("slug", input.Slug, &fields),
		Parent: taxonomy.ParentChange{Set: set, ID: parent},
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
	httpapi.Success(c, http.StatusOK, presentCategory(updated))
}

func (h *CategoryHandler) move(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input struct {
		Direction json.RawMessage `json:"direction"`
	}
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	var fields []apperror.FieldError
	direction := optionalNullable("direction", input.Direction, &fields)
	if len(fields) > 0 {
		httpapi.Fail(c, validation(fields))
		return
	}
	moved, err := h.service.Move(c.Request.Context(), c.Param("id"), taxonomy.MoveDirection(direction))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentCategory(moved))
}

func (h *CategoryHandler) delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}

func (h *CategoryHandler) get(c *gin.Context) {
	found, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentCategory(found))
}

func (h *CategoryHandler) list(c *gin.Context) {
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
	items := make([]categoryResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, presentCategory(item))
	}
	httpapi.Success(c, http.StatusOK, categoryListResponse{
		Items:      items,
		Pagination: pagination{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages},
	})
}

func (h *CategoryHandler) tree(c *gin.Context) {
	roots, err := h.service.Tree(c.Request.Context())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentTree(roots))
}

// nullableString reads a field where JSON null is a value: set reports whether
// the key was present, and the result is nil for null. A non-string value
// records code "type"; the value is never echoed.
func nullableString(name string, raw json.RawMessage, fields *[]apperror.FieldError) (value *string, set bool) {
	if raw == nil {
		return nil, false
	}
	if string(raw) == "null" {
		return nil, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "type"})
		return nil, true
	}
	return &s, true
}

// optionalNullable returns "" for an absent key or JSON null and the decoded
// string otherwise; a non-string value records code "type".
func optionalNullable(name string, raw json.RawMessage, fields *[]apperror.FieldError) string {
	value, _ := nullableString(name, raw, fields)
	if value == nil {
		return ""
	}
	return *value
}
