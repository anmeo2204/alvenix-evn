package calendarhttp

import (
	"context"
	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
	"net/http"
	"strconv"
	"time"
)

type service interface {
	CreateHoliday(context.Context, calendar.Holiday) (calendar.Holiday, error)
	UpdateHoliday(context.Context, calendar.Holiday) (calendar.Holiday, error)
	DeleteHoliday(context.Context, string) error
	ListHolidays(context.Context, time.Time, time.Time) ([]calendar.Holiday, error)
	Get(context.Context, int, int) (calendar.Month, error)
	SetNormDays(context.Context, int, int, int) error
	Recompute(context.Context, int, int) error
	Publish(context.Context, int, int, string) error
	Lock(context.Context, int, int, string) error
	Reopen(context.Context, int, int) error
	SuggestHolidays(context.Context, int) ([]calendar.Suggestion, error)
}

// Handler serves calendar management routes.
type Handler struct {
	s          service
	auth, csrf gin.HandlerFunc
	az         rbachttp.Authorizer
}

func New(s service, a, c gin.HandlerFunc, az rbachttp.Authorizer) *Handler {
	return &Handler{s, a, c, az}
}
func (h *Handler) Register(api *gin.RouterGroup) {
	g := api.Group("/calendar", func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, h.auth)
	g.GET("/holidays", h.require(rbac.CalendarList), h.list)
	g.GET("/holidays/suggestions", h.require(rbac.CalendarList), h.suggest)
	g.POST("/holidays", h.csrf, h.require(rbac.CalendarCreate), h.create)
	g.PUT("/holidays/:id", h.csrf, h.require(rbac.CalendarUpdate), h.update)
	g.DELETE("/holidays/:id", h.csrf, h.require(rbac.CalendarDelete), h.delete)
	g.GET("/months/:year/:month", h.require(rbac.CalendarRead), h.month)
	g.PUT("/months/:year/:month", h.csrf, h.require(rbac.CalendarUpdate), h.norm)
	g.POST("/months/:year/:month/recompute", h.csrf, h.require(rbac.CalendarUpdate), h.recompute)
	g.POST("/months/:year/:month/publish", h.csrf, h.require(rbac.CalendarPublish), h.publish)
	g.POST("/months/:year/:month/lock", h.csrf, h.require(rbac.CalendarPublish), h.lock)
	g.POST("/months/:year/:month/reopen", h.csrf, h.require(rbac.CalendarPublish), h.reopen)
}
func (h *Handler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.az, p)
}
func params(c *gin.Context) (int, int, bool) {
	y, e := strconv.Atoi(c.Param("year"))
	if e != nil {
		return 0, 0, false
	}
	m, e := strconv.Atoi(c.Param("month"))
	return y, m, e == nil
}
func (h *Handler) list(c *gin.Context) {
	y, e := strconv.Atoi(c.Query("year"))
	if e != nil || y < 1 {
		httpapi.Fail(c, apperror.New(apperror.Validation, "Invalid year", nil))
		return
	}
	items, e := h.s.ListHolidays(c.Request.Context(), time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(y, 12, 31, 23, 59, 59, 0, time.UTC))
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"items": httpapi.NonNil(items)})
}
func (h *Handler) suggest(c *gin.Context) {
	y, e := strconv.Atoi(c.Query("year"))
	if e != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "Invalid year", nil))
		return
	}
	items, e := h.s.SuggestHolidays(c.Request.Context(), y)
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"items": httpapi.NonNil(items)})
}

type holidayInput struct {
	Day        time.Time `json:"day"`
	Label      string    `json:"label"`
	LunarLabel *string   `json:"lunar_label"`
	Kind       string    `json:"kind"`
}

func (h *Handler) decode(c *gin.Context) (holidayInput, bool) {
	var x holidayInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if e := httpapi.BindJSON(c, &x); e != nil {
		httpapi.Fail(c, e)
		return x, false
	}
	return x, true
}
func (h *Handler) create(c *gin.Context) {
	x, ok := h.decode(c)
	if !ok {
		return
	}
	v, e := h.s.CreateHoliday(c.Request.Context(), calendar.Holiday{Day: x.Day, Label: x.Label, LunarLabel: x.LunarLabel, Kind: x.Kind})
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusCreated, v)
}
func (h *Handler) update(c *gin.Context) {
	x, ok := h.decode(c)
	if !ok {
		return
	}
	v, e := h.s.UpdateHoliday(c.Request.Context(), calendar.Holiday{ID: c.Param("id"), Day: x.Day, Label: x.Label, LunarLabel: x.LunarLabel, Kind: x.Kind})
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, v)
}
func (h *Handler) delete(c *gin.Context) {
	if e := h.s.DeleteHoliday(c.Request.Context(), c.Param("id")); e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"deleted": true})
}
func (h *Handler) month(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		c.Status(400)
		return
	}
	v, e := h.s.Get(c.Request.Context(), y, m)
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, 200, v)
}
func (h *Handler) norm(c *gin.Context) {
	y, m, ok := params(c)
	var x struct {
		NormDays int `json:"norm_days"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if !ok {
		c.Status(400)
		return
	}
	if e := httpapi.BindJSON(c, &x); e != nil {
		httpapi.Fail(c, e)
		return
	}
	if e := h.s.SetNormDays(c.Request.Context(), y, m, x.NormDays); e != nil {
		httpapi.Fail(c, e)
		return
	}
	h.month(c)
}
func (h *Handler) recompute(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		c.Status(400)
		return
	}
	if e := h.s.Recompute(c.Request.Context(), y, m); e != nil {
		httpapi.Fail(c, e)
		return
	}
	h.month(c)
}
func (h *Handler) actor(c *gin.Context) string {
	p, _ := identity.PrincipalFromContext(c.Request.Context())
	return p.User.ID
}
func (h *Handler) publish(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		c.Status(400)
		return
	}
	if e := h.s.Publish(c.Request.Context(), y, m, h.actor(c)); e != nil {
		httpapi.Fail(c, e)
		return
	}
	h.month(c)
}
func (h *Handler) lock(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		c.Status(400)
		return
	}
	if e := h.s.Lock(c.Request.Context(), y, m, h.actor(c)); e != nil {
		httpapi.Fail(c, e)
		return
	}
	h.month(c)
}
func (h *Handler) reopen(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		c.Status(400)
		return
	}
	if e := h.s.Reopen(c.Request.Context(), y, m); e != nil {
		httpapi.Fail(c, e)
		return
	}
	h.month(c)
}
