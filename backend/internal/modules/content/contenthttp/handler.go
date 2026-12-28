package contenthttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const maxBodyBytes = 1 << 20

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Handler struct {
	service *content.Service
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
	authz   rbachttp.Authorizer
}

// New takes the session middleware from cmd/api: auth is Auth(), csrf is CSRF().
// authz decides the content.* permissions and is normally an
// *rbac.AuthorizationService.
func New(service *content.Service, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *Handler {
	return &Handler{service: service, auth: auth, csrf: csrf, authz: authz}
}

// noStore marks every Content response as uncacheable. It runs before auth and
// csrf so their 401 and 403 responses carry the header too.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

// Register mounts /contents. Reads run noStore, auth, RequirePermission, then
// the handler. POST, PATCH and DELETE run noStore, auth, csrf, RequirePermission,
// then the handler, so CSRF and Origin are checked before the authorizer is
// consulted and authorization runs before ID validation. The six lifecycle
// transitions (POST /:id/publish and so on) follow the same order and all need
// content.publish. Each RequirePermission is built here, so a permission
// outside the catalog panics at startup.
func (h *Handler) Register(api *gin.RouterGroup) {
	contents := api.Group("/contents", noStore, h.auth)
	contents.GET("", h.require(rbac.ContentList), h.list)
	contents.GET("/deleted", h.require(rbac.ContentRestore), h.listDeleted)
	contents.GET("/:id/media", h.require(rbac.ContentRead), h.getMedia)
	contents.PUT("/:id/media", h.csrf, h.require(rbac.ContentUpdate), h.putMedia)
	contents.GET("/:id", h.require(rbac.ContentRead), h.get)
	contents.POST("", h.csrf, h.require(rbac.ContentCreate), h.create)
	contents.PATCH("/:id", h.csrf, h.require(rbac.ContentUpdate), h.update)
	contents.DELETE("/:id", h.csrf, h.require(rbac.ContentDelete), h.delete)
	contents.POST("/:id/undelete", h.csrf, h.require(rbac.ContentRestore), h.transition(h.service.Undelete))
	contents.DELETE("/:id/purge", h.csrf, h.require(rbac.ContentPurge), h.purge)
	contents.POST("/:id/publish", h.csrf, h.require(rbac.ContentPublish), h.transition(h.service.Publish))
	contents.POST("/:id/schedule", h.csrf, h.require(rbac.ContentPublish), h.schedule)
	contents.POST("/:id/cancel-schedule", h.csrf, h.require(rbac.ContentPublish), h.transition(h.service.CancelSchedule))
	contents.POST("/:id/unpublish", h.csrf, h.require(rbac.ContentPublish), h.transition(h.service.Unpublish))
	contents.POST("/:id/archive", h.csrf, h.require(rbac.ContentPublish), h.transition(h.service.Archive))
	contents.POST("/:id/restore", h.csrf, h.require(rbac.ContentPublish), h.transition(h.service.Restore))
}

func (h *Handler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.authz, p)
}

// createRequest lists only the client-controlled fields, so id, timestamps and
// unknown JSON fields are ignored by decoding.
type createRequest struct {
	Title  string `json:"title"`
	Slug   string `json:"slug"`
	Body   string `json:"body"`
	Status string `json:"status"`
}

// updateRequest keeps each field's raw JSON so an absent key (nil), JSON null
// and a value stay distinguishable. As in createRequest, id, timestamps,
// deleted_at and unknown keys are ignored by decoding.
type updateRequest struct {
	Title  json.RawMessage `json:"title"`
	Slug   json.RawMessage `json:"slug"`
	Body   json.RawMessage `json:"body"`
	Status json.RawMessage `json:"status"`
}

// contentResponse is the 9-field content object of every Content response.
// scheduled_at and published_at are null or an RFC 3339 UTC time.
type contentResponse struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Slug        string         `json:"slug"`
	Body        string         `json:"body"`
	Status      content.Status `json:"status"`
	ScheduledAt *time.Time     `json:"scheduled_at"`
	PublishedAt *time.Time     `json:"published_at"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type listResponse struct {
	Items      []contentResponse `json:"items"`
	Pagination pagination        `json:"pagination"`
}

func present(c content.Content) contentResponse {
	return contentResponse{
		ID: c.ID, Title: c.Title, Slug: c.Slug, Body: c.Body, Status: c.Status,
		ScheduledAt: utcOrNil(c.ScheduledAt), PublishedAt: utcOrNil(c.PublishedAt),
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}
}

func utcOrNil(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}

func (h *Handler) create(c *gin.Context) {
	// An oversized body makes BindJSON fail with a 400 validation error.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input createRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	created, err := h.service.Create(c.Request.Context(), content.CreateInput{
		Title: input.Title, Slug: input.Slug, Body: input.Body, Status: input.Status,
	})
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, present(created))
}

func (h *Handler) update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input updateRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	var fields []apperror.FieldError
	in := content.UpdateInput{
		Title:  optionalString("title", input.Title, &fields),
		Slug:   optionalString("slug", input.Slug, &fields),
		Body:   optionalString("body", input.Body, &fields),
		Status: optionalString("status", input.Status, &fields),
	}
	if len(fields) > 0 {
		err := apperror.New(apperror.Validation, "", nil)
		err.Fields = fields
		httpapi.Fail(c, err)
		return
	}
	updated, err := h.service.Update(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, present(updated))
}

func (h *Handler) delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}

func (h *Handler) purge(c *gin.Context) {
	if err := h.service.Purge(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}

// deletedResponse is a content object plus deleted_at; only the deleted list
// shows it.
type deletedResponse struct {
	contentResponse
	DeletedAt time.Time `json:"deleted_at"`
}

func (h *Handler) listDeleted(c *gin.Context) {
	q := c.Request.URL.Query()
	page, perPage := content.DefaultPage, content.DefaultPerPage
	var fields []apperror.FieldError
	for name, dst := range map[string]*int{"page": &page, "per_page": &perPage} {
		if !q.Has(name) {
			continue
		}
		n, err := strconv.Atoi(q.Get(name))
		if err != nil {
			fields = append(fields, apperror.FieldError{Field: name, Code: "type"})
			continue
		}
		*dst = n
	}
	if len(fields) > 0 {
		httpapi.Fail(c, validation(fields...))
		return
	}
	result, err := h.service.ListDeleted(c.Request.Context(), page, perPage)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	items := make([]deletedResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, deletedResponse{present(item.Content), item.DeletedAt.UTC()})
	}
	httpapi.Success(c, http.StatusOK, struct {
		Items      []deletedResponse `json:"items"`
		Pagination pagination        `json:"pagination"`
	}{items, pagination{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages}})
}

// transition serves the five lifecycle routes that take no body: the request
// body is ignored, the service validates :id and applies the transition.
func (h *Handler) transition(apply func(context.Context, string) (content.Content, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		changed, err := apply(c.Request.Context(), c.Param("id"))
		if err != nil {
			httpapi.Fail(c, err)
			return
		}
		httpapi.Success(c, http.StatusOK, present(changed))
	}
}

// scheduleRequest keeps scheduled_at raw so an absent key, JSON null, a
// non-string and a string stay distinguishable.
type scheduleRequest struct {
	ScheduledAt json.RawMessage `json:"scheduled_at"`
}

// schedule checks :id before the body, so an invalid id is reported alone. The
// body errors name only scheduled_at and never echo the client value; a time
// that is not in the future is rejected by the service (min).
func (h *Handler) schedule(c *gin.Context) {
	id := c.Param("id")
	if !uuidPattern.MatchString(id) {
		httpapi.Fail(c, validation(apperror.FieldError{Field: "id", Code: "uuid"}))
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input scheduleRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	at, code := parseScheduledAt(input.ScheduledAt)
	if code != "" {
		httpapi.Fail(c, validation(apperror.FieldError{Field: "scheduled_at", Code: code}))
		return
	}
	scheduled, err := h.service.Schedule(c.Request.Context(), id, at)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, present(scheduled))
}

// parseScheduledAt returns the RFC 3339 time (with a zone) or an error code:
// required for an absent key or null, type for a non-string, format for a
// string that is not RFC 3339.
func parseScheduledAt(raw json.RawMessage) (time.Time, string) {
	if raw == nil || string(raw) == "null" {
		return time.Time{}, "required"
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return time.Time{}, "type"
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, "format"
	}
	return at, ""
}

func validation(fields ...apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

// optionalString returns nil for an absent key and the decoded string
// otherwise. JSON null records code "required" and a non-string value code
// "type", both against the field name; the value is never echoed.
func optionalString(name string, raw json.RawMessage, fields *[]apperror.FieldError) *string {
	if raw == nil {
		return nil
	}
	if string(raw) == "null" {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "required"})
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "type"})
		return nil
	}
	return &value
}

func (h *Handler) get(c *gin.Context) {
	found, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, present(found))
}

func (h *Handler) list(c *gin.Context) {
	params, err := parseListQuery(c.Request.URL.Query())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	result, err := h.service.List(c.Request.Context(), params)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	items := make([]contentResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, present(item))
	}
	httpapi.Success(c, http.StatusOK, listResponse{
		Items:      items,
		Pagination: pagination{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages},
	})
}

// parseListQuery fills defaults for absent parameters and parses integers.
// Value rules (ranges, allowed sort/order/status) belong to the service.
// Unknown parameters are ignored.
func parseListQuery(q url.Values) (content.ListParams, error) {
	params := content.ListParams{
		Page: content.DefaultPage, PerPage: content.DefaultPerPage,
		Sort: content.SortCreatedAt, Order: content.OrderDesc,
	}
	var fields []apperror.FieldError
	number := func(name string, dst *int) {
		if !q.Has(name) {
			return
		}
		n, err := strconv.Atoi(q.Get(name))
		if err != nil {
			fields = append(fields, apperror.FieldError{Field: name, Code: "type"})
			return
		}
		*dst = n
	}
	number("page", &params.Page)
	number("per_page", &params.PerPage)
	if q.Has("status") && q.Get("status") == "" {
		// An empty status is invalid, not "no filter".
		fields = append(fields, apperror.FieldError{Field: "status", Code: "oneof"})
	}
	// Only the first value of a repeated parameter counts (q.Get). An empty or
	// malformed id is invalid, not "no filter"; an unknown valid id is not an
	// error and simply matches nothing.
	linkFilter := func(name string, dst *string) {
		if !q.Has(name) {
			return
		}
		value := q.Get(name)
		if !uuidPattern.MatchString(value) {
			fields = append(fields, apperror.FieldError{Field: name, Code: "uuid"})
			return
		}
		*dst = strings.ToLower(value)
	}
	linkFilter("category_id", &params.CategoryID)
	linkFilter("tag_id", &params.TagID)
	if len(fields) > 0 {
		err := apperror.New(apperror.Validation, "", nil)
		err.Fields = fields
		return content.ListParams{}, err
	}
	if q.Has("sort") {
		params.Sort = q.Get("sort")
	}
	if q.Has("order") {
		params.Order = q.Get("order")
	}
	params.Status = content.Status(q.Get("status"))
	return params, nil
}
