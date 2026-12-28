package staffhttp

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/staff"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const maxBodyBytes = 1 << 20

type Handler struct {
	service    *staff.Service
	auth, csrf gin.HandlerFunc
	authz      rbachttp.Authorizer
}

func New(s *staff.Service, auth, csrf gin.HandlerFunc, authz rbachttp.Authorizer) *Handler {
	return &Handler{service: s, auth: auth, csrf: csrf, authz: authz}
}
func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }
func (h *Handler) Register(api *gin.RouterGroup) {
	g := api.Group("/staff/employees", noStore, h.auth)
	g.GET("", h.require(rbac.Permission(staff.PermList)), h.list)
	g.GET("/:id", h.require(rbac.Permission(staff.PermRead)), h.get)
	g.POST("", h.csrf, h.require(rbac.Permission(staff.PermCreate)), h.create)
	g.PUT("/:id", h.csrf, h.require(rbac.Permission(staff.PermUpdate)), h.update)
	g.POST("/:id/deactivate", h.csrf, h.require(rbac.Permission(staff.PermUpdate)), h.deactivate)
}
func (h *Handler) require(p rbac.Permission) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.authz, p)
}

type request struct {
	HRCode    string  `json:"hr_code"`
	FullName  string  `json:"full_name"`
	ShortName string  `json:"short_name"`
	UserID    *string `json:"user_id"`
}
type response struct {
	Items      []staff.Employee `json:"items"`
	Pagination *pagination      `json:"pagination,omitempty"`
	Employee   *staff.Employee  `json:"employee,omitempty"`
}
type pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func (h *Handler) list(c *gin.Context) {
	page, err := queryInt(c, "page", 1)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	per, err := queryInt(c, "per_page", staff.DefaultPerPage)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	var active *bool
	if v := c.Query("active"); v != "" {
		b, e := strconv.ParseBool(v)
		if e != nil {
			httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
			return
		}
		active = &b
	}
	r, e := h.service.List(c.Request.Context(), staff.ListParams{Q: c.Query("q"), Active: active, Page: page, PerPage: per})
	if e != nil {
		httpapi.Fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, response{Items: httpapi.NonNil(r.Items), Pagination: &pagination{r.Page, r.PerPage, r.Total, r.TotalPages}})
}
func queryInt(c *gin.Context, k string, d int) (int, error) {
	v := c.Query(k)
	if v == "" {
		return d, nil
	}
	n, e := strconv.Atoi(v)
	if e != nil {
		return 0, apperror.New(apperror.Validation, "", nil)
	}
	return n, nil
}
func (h *Handler) get(c *gin.Context) {
	e, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, e)
}
func (h *Handler) create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var in request
	if err := httpapi.BindJSON(c, &in); err != nil {
		httpapi.Fail(c, err)
		return
	}
	e, err := h.service.Create(c.Request.Context(), staff.CreateInput{HRCode: in.HRCode, FullName: in.FullName, ShortName: in.ShortName, UserID: in.UserID})
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, e)
}
func (h *Handler) update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var in request
	if err := httpapi.BindJSON(c, &in); err != nil {
		httpapi.Fail(c, err)
		return
	}
	e, err := h.service.Update(c.Request.Context(), c.Param("id"), staff.UpdateInput{HRCode: &in.HRCode, FullName: &in.FullName, ShortName: &in.ShortName, UserID: &in.UserID})
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, e)
}
func (h *Handler) deactivate(c *gin.Context) {
	if err := h.service.Deactivate(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"ok": true})
}
