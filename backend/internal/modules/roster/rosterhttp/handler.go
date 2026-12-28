package rosterhttp

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
	"net/http"
	"strconv"
	"time"
)

const maxBodyBytes = 1 << 20

type service interface {
	MonthStatus(context.Context, int, int) (string, error)
	NormDays(context.Context, int, int) (int, error)
	GetMonth(context.Context, int, int) ([]roster.Assignment, []roster.OffDay, []roster.ShiftType, error)
	Validate(context.Context, int, int) ([]roster.Violation, []roster.Violation, error)
	SetAssignment(context.Context, time.Time, string, string) error
	ClearAssignment(context.Context, time.Time, string) error
	AddOffDay(context.Context, roster.OffDay) error
	RemoveOffDay(context.Context, time.Time, string) error
	RequestSwap(context.Context, string, string, string, string) (roster.Swap, error)
	Approve(context.Context, string, string) error
	Reject(context.Context, string, string) error
	Cancel(context.Context, string, string) error
	List(context.Context, int, int, string) ([]roster.Swap, error)
	ImportSchedule(context.Context, int, int, []roster.DayShifts) (roster.ImportResult, error)
	ResetMonth(context.Context, int, int) error
}
type Handler struct {
	s          service
	auth, csrf gin.HandlerFunc
	az         rbachttp.Authorizer
}

func New(s service, auth, csrf gin.HandlerFunc, az rbachttp.Authorizer) *Handler {
	return &Handler{s, auth, csrf, az}
}
func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }
func (h *Handler) Register(api *gin.RouterGroup) {
	g := api.Group("/roster", noStore, h.auth)
	g.GET("/months/:year/:month", h.require(roster.PermRead), h.month)
	g.GET("/months/:year/:month/validate", h.require(roster.PermRead), h.validate)
	g.POST("/months/:year/:month/import/sheets", h.csrf, h.require(roster.PermUpdate), h.importSheets)
	g.POST("/months/:year/:month/import", h.csrf, h.require(roster.PermUpdate), h.importSchedule)
	g.POST("/months/:year/:month/import-text", h.csrf, h.require(roster.PermUpdate), h.importText)
	g.DELETE("/months/:year/:month/assignments", h.csrf, h.require(roster.PermUpdate), h.reset)
	g.PUT("/assignments", h.csrf, h.require(roster.PermUpdate), h.set)
	g.DELETE("/assignments", h.csrf, h.require(roster.PermUpdate), h.clear)
	g.POST("/off-days", h.csrf, h.require(roster.PermUpdate), h.addOff)
	g.DELETE("/off-days", h.csrf, h.require(roster.PermUpdate), h.removeOff)
	g.POST("/swaps", h.csrf, h.require(roster.PermSwap), h.requestSwap)
	g.GET("/swaps", h.require(roster.PermRead), h.listSwaps)
	g.POST("/swaps/:id/approve", h.csrf, h.require(roster.PermApprove), h.approveSwap)
	g.POST("/swaps/:id/reject", h.csrf, h.require(roster.PermApprove), h.rejectSwap)
	g.POST("/swaps/:id/cancel", h.csrf, h.require(roster.PermSwap), h.cancelSwap)
}
func (h *Handler) require(p string) gin.HandlerFunc {
	return rbachttp.RequirePermission(h.az, rbac.Permission(p))
}
func params(c *gin.Context) (int, int, bool) {
	y, e := strconv.Atoi(c.Param("year"))
	if e != nil {
		return 0, 0, false
	}
	m, e := strconv.Atoi(c.Param("month"))
	return y, m, e == nil && m >= 1 && m <= 12
}
func (h *Handler) month(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	a, o, t, e := h.s.GetMonth(c.Request.Context(), y, m)
	if e != nil {
		fail(c, e)
		return
	}
	status, e := h.s.MonthStatus(c.Request.Context(), y, m)
	if e != nil {
		fail(c, e)
		return
	}
	norm, e := h.s.NormDays(c.Request.Context(), y, m)
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"assignments": httpapi.NonNil(a), "off_days": httpapi.NonNil(o), "shift_types": httpapi.NonNil(t), "status": status, "norm_days": norm})
}
func (h *Handler) validate(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	v, w, e := h.s.Validate(c.Request.Context(), y, m)
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"violations": httpapi.NonNil(v), "warnings": httpapi.NonNil(w)})
}

// reset removes every assignment (shifts and HC) of a draft month; off days, holidays and norm days stay.
func (h *Handler) reset(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	if e := h.s.ResetMonth(c.Request.Context(), y, m); e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"ok": true})
}

type assignmentRequest struct {
	Date       time.Time `json:"date"`
	EmployeeID string    `json:"employee_id"`
	ShiftCode  string    `json:"shift_code"`
}

func (h *Handler) set(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var x assignmentRequest
	if e := httpapi.BindJSON(c, &x); e != nil {
		httpapi.Fail(c, e)
		return
	}
	if e := h.s.SetAssignment(c.Request.Context(), x.Date, x.EmployeeID, x.ShiftCode); e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"ok": true})
}

type offRequest struct {
	EmployeeID string    `json:"employee_id"`
	Date       time.Time `json:"date"`
	Kind       string    `json:"kind"`
	Note       string    `json:"note"`
}

func (h *Handler) addOff(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var x offRequest
	if e := httpapi.BindJSON(c, &x); e != nil {
		httpapi.Fail(c, e)
		return
	}
	if e := h.s.AddOffDay(c.Request.Context(), roster.OffDay{EmployeeID: x.EmployeeID, Date: x.Date, Kind: x.Kind, Note: x.Note}); e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusCreated, gin.H{"ok": true})
}
func (h *Handler) clear(c *gin.Context)     { h.remove(c, false) }
func (h *Handler) removeOff(c *gin.Context) { h.remove(c, true) }
func (h *Handler) remove(c *gin.Context, off bool) {
	d, e := time.Parse("2006-01-02", c.Query("date"))
	if e != nil || c.Query("employee_id") == "" {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	if off {
		e = h.s.RemoveOffDay(c.Request.Context(), d, c.Query("employee_id"))
	} else {
		e = h.s.ClearAssignment(c.Request.Context(), d, c.Query("employee_id"))
	}
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"ok": true})
}

// publicMessages explains rule rejections to the user; the first match wins.
var publicMessages = []struct {
	err error
	msg string
}{
	{roster.ErrSlotTaken, "Ca này trong ngày đã có người khác. Bỏ ca của người đó trước rồi chọn lại."},
	{roster.ErrHasSwaps, "Tháng này đã có yêu cầu đổi ca tham chiếu tới các ca hiện tại nên không thay hoặc xóa toàn bộ được."},
	{roster.ErrEmployeeBusy, "Nhân viên đã có ca khác trong ngày này."},
	{roster.ErrMonthNotEditable, "Tháng không ở trạng thái nháp nên không sửa được."},
	{roster.ErrHCNotWorkday, "Chỉ xếp hành chính (HC) vào ngày làm việc, không xếp vào thứ 7, Chủ nhật hay ngày lễ."},
	{roster.ErrOffDay, "Nhân viên đang nghỉ ngày này. Bỏ ngày nghỉ trước rồi chọn lại."},
	{roster.ErrEmployeeInactive, "Nhân viên không còn hoạt động."},
}

func publicMessage(e error) string {
	for _, m := range publicMessages {
		if errors.Is(e, m.err) {
			return m.msg
		}
	}
	return ""
}
func fail(c *gin.Context, e error) {
	switch {
	case errors.Is(e, roster.ErrMonthNotEditable), errors.Is(e, roster.ErrSlotTaken), errors.Is(e, roster.ErrEmployeeBusy), errors.Is(e, roster.ErrHasSwaps):
		httpapi.Fail(c, apperror.New(apperror.Conflict, publicMessage(e), e))
	case errors.Is(e, roster.ErrImportInvalid):
		httpapi.Fail(c, apperror.New(apperror.Validation, e.Error(), e))
	case errors.Is(e, roster.ErrEmployeeInactive), errors.Is(e, roster.ErrShiftNotAllowed), errors.Is(e, roster.ErrOffDay):
		httpapi.Fail(c, apperror.New(apperror.Validation, publicMessage(e), e))
	case errors.Is(e, roster.ErrNotFound):
		httpapi.Fail(c, apperror.New(apperror.NotFound, "", e))
	default:
		if errors.Is(e, roster.ErrSwapPendingExists) || errors.Is(e, roster.ErrSwapNotPending) || errors.Is(e, roster.ErrSwapRequester) || errors.Is(e, roster.ErrSwapSelfApprove) || errors.Is(e, roster.ErrSwapViolations) || errors.Is(e, roster.ErrSwapStale) {
			message := ""
			if errors.Is(e, roster.ErrSwapViolations) || errors.Is(e, roster.ErrSwapStale) {
				message = e.Error()
			}
			httpapi.Fail(c, apperror.New(apperror.Conflict, message, e))
			return
		}
		httpapi.Fail(c, e)
	}
}

type swapRequest struct {
	AssignmentID string `json:"assignment_id"`
	ToEmployeeID string `json:"to_employee_id"`
	Reason       string `json:"reason"`
}

func caller(c *gin.Context) (string, bool) {
	p, ok := identity.PrincipalFromContext(c.Request.Context())
	return p.User.ID, ok
}
func (h *Handler) requestSwap(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var x swapRequest
	if e := httpapi.BindJSON(c, &x); e != nil {
		httpapi.Fail(c, e)
		return
	}
	u, ok := caller(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return
	}
	s, e := h.s.RequestSwap(c.Request.Context(), x.AssignmentID, x.ToEmployeeID, x.Reason, u)
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusCreated, s)
}
func (h *Handler) listSwaps(c *gin.Context) {
	y, e := strconv.Atoi(c.Query("year"))
	if e != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	m, e := strconv.Atoi(c.Query("month"))
	if e != nil || m < 1 || m > 12 {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	items, e := h.s.List(c.Request.Context(), y, m, c.Query("status"))
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"items": httpapi.NonNil(items)})
}
func (h *Handler) swapAction(c *gin.Context, fn func(context.Context, string, string) error) {
	u, ok := caller(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return
	}
	if e := fn(c.Request.Context(), c.Param("id"), u); e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"ok": true})
}
func (h *Handler) approveSwap(c *gin.Context) { h.swapAction(c, h.s.Approve) }
func (h *Handler) rejectSwap(c *gin.Context)  { h.swapAction(c, h.s.Reject) }
func (h *Handler) cancelSwap(c *gin.Context)  { h.swapAction(c, h.s.Cancel) }
