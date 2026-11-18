package contenthttp

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

// PublicHandler serves the unauthenticated read API for published content. It
// has no session, CSRF or permission middleware by design.
type PublicHandler struct {
	service *content.PublicService
}

func NewPublic(service *content.PublicService) *PublicHandler {
	return &PublicHandler{service: service}
}

// Register mounts /public/contents with GET "" and GET "/:slug" only. Other
// methods get 405 from the router.
func (h *PublicHandler) Register(api *gin.RouterGroup) {
	public := api.Group("/public/contents", noStore)
	public.GET("", h.list)
	public.GET("/:slug", h.get)
}

// publicResponse is the 5-field public content object. published_at is a
// non-null RFC 3339 UTC time because only published entries are served.
type publicResponse struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Slug        string    `json:"slug"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
}

type publicListResponse struct {
	Items      []publicResponse `json:"items"`
	Pagination pagination       `json:"pagination"`
}

func presentPublic(c content.Content) publicResponse {
	var publishedAt time.Time
	if c.PublishedAt != nil {
		publishedAt = c.PublishedAt.UTC()
	}
	return publicResponse{ID: c.ID, Title: c.Title, Slug: c.Slug, Body: c.Body, PublishedAt: publishedAt}
}

func (h *PublicHandler) list(c *gin.Context) {
	page, perPage, err := parsePublicQuery(c.Request.URL.Query())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	result, err := h.service.ListPublished(c.Request.Context(), page, perPage)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	items := make([]publicResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, presentPublic(item))
	}
	httpapi.Success(c, http.StatusOK, publicListResponse{
		Items:      items,
		Pagination: pagination{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages},
	})
}

// get never logs or echoes the slug.
func (h *PublicHandler) get(c *gin.Context) {
	found, err := h.service.GetBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentPublic(found))
}

// parsePublicQuery reads only page and per_page. Every other parameter
// (status, sort, order, category_id, tag_id, ...) is ignored. A present but
// non-integer value, including an empty one, is code type. Range rules belong
// to the service.
func parsePublicQuery(q url.Values) (page, perPage int, err error) {
	page, perPage = content.DefaultPage, content.DefaultPerPage
	var fields []apperror.FieldError
	number := func(name string, dst *int) {
		if !q.Has(name) {
			return
		}
		n, convErr := strconv.Atoi(q.Get(name))
		if convErr != nil {
			fields = append(fields, apperror.FieldError{Field: name, Code: "type"})
			return
		}
		*dst = n
	}
	number("page", &page)
	number("per_page", &perPage)
	if len(fields) > 0 {
		return 0, 0, validation(fields...)
	}
	return page, perPage, nil
}
