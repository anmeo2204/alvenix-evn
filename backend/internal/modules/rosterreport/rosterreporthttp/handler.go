package rosterreporthttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

type service interface {
	MonthStats(context.Context, int, int) ([]rosterreport.EmployeeStats, error)
	MonthData(context.Context, int, int) (rosterreport.MonthData, error)
	YearSummary(context.Context, int) (rosterreport.YearSummary, error)
}
type Handler struct {
	s     service
	auth  gin.HandlerFunc
	authz rbachttp.Authorizer
}

func New(s service, auth gin.HandlerFunc, authz rbachttp.Authorizer) *Handler {
	return &Handler{s, auth, authz}
}
func (h *Handler) Register(api *gin.RouterGroup) {
	g := api.Group("/rosterreport", noStore, h.auth, rbachttp.RequirePermission(h.authz, rbac.Permission(rosterreport.PermRead)))
	g.GET("/months/:year/:month/stats", h.month)
	g.GET("/years/:year/summary", h.year)
	export := api.Group("/rosterreport", noStore, h.auth, rbachttp.RequirePermission(h.authz, rbac.Permission(rosterreport.PermExport)))
	export.GET("/months/:year/:month/export", h.export)
}

func (h *Handler) export(c *gin.Context) {
	y, ok := period(c, "year")
	if !ok {
		return
	}
	m, ok := period(c, "month")
	if !ok || m > 12 {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	data, err := h.s.MonthData(c.Request.Context(), y, m)
	if err != nil {
		fail(c, err)
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	days := time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	last := 3 + days
	_ = f.SetCellValue(sheet, "A1", "TRUNG TÂM ĐIỀU ĐỘ HỆ THỐNG ĐIỆN THÀNH PHỐ HÀ NỘI")
	_ = f.SetCellValue(sheet, "D1", "LỊCH PHÂN CA LÀM VIỆC")
	_ = f.SetCellValue(sheet, "A2", "Phòng Công nghệ")
	_ = f.SetCellValue(sheet, "R2", fmt.Sprintf("Tháng: %02d/%04d", m, y))
	for col, v := range []string{"STT", "Mã HSNS", "Tên nhân viên"} {
		cell, _ := excelize.CoordinatesToCellName(col+1, 4)
		_ = f.SetCellValue(sheet, cell, v)
	}
	for day := 1; day <= days; day++ {
		col := day + 3
		c1, _ := excelize.CoordinatesToCellName(col, 4)
		_ = f.SetCellValue(sheet, c1, fmt.Sprintf("%02d", day))
		c2, _ := excelize.CoordinatesToCellName(col, 5)
		date := time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC)
		_ = f.SetCellValue(sheet, c2, []string{"CN", "T2", "T3", "T4", "T5", "T6", "T7"}[date.Weekday()])
	}
	cellTotal, _ := excelize.CoordinatesToCellName(last+1, 4)
	cellNight, _ := excelize.CoordinatesToCellName(last+2, 4)
	_ = f.SetCellValue(sheet, cellTotal, "Tổng công")
	_ = f.SetCellValue(sheet, cellNight, "Số ca đêm")
	stats := rosterreport.CalculateMonth(data)
	assigned := map[string]string{}
	for _, a := range data.Assignments {
		assigned[a.EmployeeID+"/"+a.Date.Format("2006-01-02")] = a.ShiftCode
	}
	for _, o := range data.OffDays {
		assigned[o.EmployeeID+"/"+o.Date.Format("2006-01-02")] = ""
	}
	for i, e := range data.Employees {
		row := i + 6
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), i+1)
		hr := data.HRCodes[e.ID]
		if hr == "" {
			hr = e.ID
		}
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), hr)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", row), e.FullName)
		for d := 1; d <= days; d++ {
			cell, _ := excelize.CoordinatesToCellName(d+3, row)
			_ = f.SetCellValue(sheet, cell, assigned[e.ID+"/"+time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")])
		}
		_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", mustCol(last+1), row), stats[i].TotalWork)
		_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", mustCol(last+2), row), stats[i].NightShifts)
	}
	weekend, _ := f.NewStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Color: []string{"#D9EAF7"}, Pattern: 1}})
	holiday, _ := f.NewStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Color: []string{"#FCE4D6"}, Pattern: 1}})
	for day := 1; day <= days; day++ {
		date := time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC)
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			col := mustCol(day + 3)
			_ = f.SetCellStyle(sheet, col+"4", col+strconv.Itoa(5+len(data.Employees)), weekend)
		}
		if data.CompanyOff[date.Format("2006-01-02")] {
			col := mustCol(day + 3)
			_ = f.SetCellStyle(sheet, col+"4", col+strconv.Itoa(5+len(data.Employees)), holiday)
		}
	}
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Orientation: ptr("landscape"), Size: ptr(9)})
	buf, err := f.WriteToBuffer()
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=roster-%04d-%02d.xlsx", y, m))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }
func period(c *gin.Context, name string) (int, bool) {
	n, e := strconv.Atoi(c.Param(name))
	if e != nil || n < 1 || n > 9999 {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return 0, false
	}
	return n, true
}
func (h *Handler) month(c *gin.Context) {
	y, ok := period(c, "year")
	if !ok {
		return
	}
	m, ok := period(c, "month")
	if !ok || m > 12 {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", errors.New("invalid month")))
		return
	}
	v, e := h.s.MonthStats(c.Request.Context(), y, m)
	if e != nil {
		fail(c, e)
		return
	}
	httpapi.Success(c, http.StatusOK, httpapi.NonNil(v))
}
func (h *Handler) year(c *gin.Context) {
	y, ok := period(c, "year")
	if !ok {
		return
	}
	v, e := h.s.YearSummary(c.Request.Context(), y)
	if e != nil {
		fail(c, e)
		return
	}
	v.Employees, v.Months = httpapi.NonNil(v.Employees), httpapi.NonNil(v.Months)
	httpapi.Success(c, http.StatusOK, v)
}
func fail(c *gin.Context, e error) {
	if errors.Is(e, rosterreport.ErrInvalidPeriod) {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", e))
		return
	}
	httpapi.Fail(c, apperror.New(apperror.Internal, "", e))
}

func ptr[T any](v T) *T    { return &v }
func mustCol(n int) string { s, _ := excelize.ColumnNumberToName(n); return s }
