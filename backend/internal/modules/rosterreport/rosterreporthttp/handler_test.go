package rosterreporthttp

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/platform/httpapi"
)

type testService struct{ data rosterreport.MonthData }

func (s testService) MonthData(context.Context, int, int) (rosterreport.MonthData, error) {
	return s.data, nil
}

func (testService) MonthStats(context.Context, int, int) ([]rosterreport.EmployeeStats, error) {
	return []rosterreport.EmployeeStats{}, nil
}

func TestExportReturnsReadableWorkbook(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	hiệp := rosterreport.Employee{ID: "h", ShortName: "NV08", FullName: "Nhân viên 08"}
	tuan := rosterreport.Employee{ID: "t", ShortName: "NV12", FullName: "Nhân viên 12"}
	data := rosterreport.MonthData{Employees: []rosterreport.Employee{hiệp, tuan}, HRCodes: map[string]string{"h": "NV0008", "t": "NV0012"}, CompanyOff: map[string]bool{}, NormDays: 22, ShiftTypes: []rosterreport.ShiftType{{Code: "C11", CompHours: .75}, {Code: "C22", CompHours: .5}, {Code: "C33", CompHours: .5}}}
	data.CompanyOff["2026-10-12"] = true
	for _, v := range []struct {
		id, code string
		day      int
	}{{"h", "C33", 1}, {"h", "C11", 3}, {"h", "C33", 6}, {"h", "C33", 9}, {"h", "C33", 20}, {"h", "C33", 25}, {"t", "C11", 1}, {"t", "C33", 10}, {"t", "C33", 16}, {"t", "C33", 21}, {"t", "C33", 26}} {
		data.Assignments = append(data.Assignments, rosterreport.Assignment{EmployeeID: v.id, ShiftCode: v.code, Date: time.Date(2026, 10, v.day, 0, 0, 0, 0, time.UTC)})
	}
	data.Assignments = append(data.Assignments, rosterreport.Assignment{EmployeeID: "t", ShiftCode: "C33", Date: time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)})
	for id, days := range map[string][]int{"h": {10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 21, 22, 23, 24, 26, 27}, "t": {2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 17, 18, 19}} {
		for _, d := range days {
			data.Assignments = append(data.Assignments, rosterreport.Assignment{EmployeeID: id, ShiftCode: "HC", Date: time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC)})
		}
	}
	New(testService{data: data}, auth, testAuthz{}).Register(r.Group("/api/v1"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/rosterreport/months/2026/10/export", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Disposition") == "" {
		t.Fatalf("status/header: %d %v", w.Code, w.Header())
	}
	f, e := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	v, e := f.GetCellValue("Sheet1", "A1")
	if e != nil || v != "TRUNG TÂM ĐIỀU ĐỘ HỆ THỐNG ĐIỆN THÀNH PHỐ HÀ NỘI" {
		t.Fatalf("A1=%q err=%v", v, e)
	}
	for cell, want := range map[string]string{"AH4": "31", "D6": "C33", "F6": "C11", "AI6": "22", "AJ6": "5", "D7": "C11", "AJ7": "5", "B6": "NV0008"} {
		got, err := f.GetCellValue("Sheet1", cell)
		if err != nil || got != want {
			t.Errorf("%s=%q err=%v want %q", cell, got, err, want)
		}
	}
	weekend, _ := f.GetCellStyle("Sheet1", "F4")
	weekday, _ := f.GetCellStyle("Sheet1", "D4")
	if weekend == weekday {
		t.Errorf("weekend style %d equals weekday style", weekend)
	}
	holiday, _ := f.GetCellStyle("Sheet1", "O4")
	if holiday == weekend || holiday == weekday {
		t.Errorf("company holiday style %d must differ from weekend %d and weekday %d", holiday, weekend, weekday)
	}
}
func (testService) YearSummary(context.Context, int) (rosterreport.YearSummary, error) {
	return rosterreport.YearSummary{}, nil
}

type testAuthz struct{}

func (testAuthz) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	return true, nil
}
func TestRoutesAndInvalidPeriod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	api := r.Group("/api/v1")
	New(testService{}, auth, testAuthz{}).Register(api)
	for _, tc := range []struct {
		path   string
		status int
	}{{"/api/v1/rosterreport/months/2026/10/stats", 200}, {"/api/v1/rosterreport/months/2026/2026/stats", 400}, {"/api/v1/rosterreport/years/2026/summary", 200}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status {
			t.Errorf("%s status=%d want %d", tc.path, w.Code, tc.status)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s cache header missing", tc.path)
		}
	}
}
