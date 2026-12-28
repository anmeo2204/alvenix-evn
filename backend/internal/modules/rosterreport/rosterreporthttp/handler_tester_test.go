package rosterreporthttp

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/platform/httpapi"
)

type testerAuthz struct{ allowed rbac.Permission }

func (a testerAuthz) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	return p == a.allowed, nil
}

func TestTesterExportMonthLengthsAndFormulaSafeText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, period := range []struct{ year, month int }{{2026, 2}, {2024, 2}, {2026, 4}, {2026, 10}} {
		period := period
		year, month := period.year, period.month
		t.Run(time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("2006-01"), func(t *testing.T) {
			name := "=1+1"
			data := rosterreport.MonthData{
				Employees: []rosterreport.Employee{
					{ID: "e1", FullName: name}, {ID: "idle", FullName: "+cmd"},
					{ID: "minus", FullName: "-1+2"}, {ID: "at", FullName: "@SUM(A1:A2)"},
					{ID: "vi", FullName: "Nhân viên 08 — Đội #1"},
				},
				HRCodes:     map[string]string{"e1": "001", "idle": "002"},
				Assignments: []rosterreport.Assignment{{EmployeeID: "e1", ShiftCode: "C33", Date: time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)}},
				CompanyOff:  map[string]bool{},
			}
			r := gin.New()
			r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
			auth := func(c *gin.Context) {
				c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
				c.Next()
			}
			New(testService{data: data}, auth, testerAuthz{allowed: rbac.Permission(rosterreport.PermExport)}).Register(r.Group("/api/v1"))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/rosterreport/months/"+time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006")+"/"+time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("1")+"/export", nil))
			if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("Cache-Control"))
			}
			wantFilename := "attachment; filename=roster-" + time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006") + "-" + time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("01") + ".xlsx"
			if got := w.Header().Get("Content-Disposition"); got != wantFilename {
				t.Fatalf("Content-Disposition=%q want %q", got, wantFilename)
			}
			book, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			days := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
			lastCol, _ := excelize.ColumnNumberToName(days + 3)
			if got, _ := book.GetCellValue("Sheet1", lastCol+"4"); got != time.Date(year, time.Month(month), days, 0, 0, 0, 0, time.UTC).Format("02") {
				t.Errorf("last date header=%q", got)
			}
			if got, _ := book.GetCellValue("Sheet1", "B6"); got != "001" {
				t.Errorf("hr_code cell=%q", got)
			}
			if got, _ := book.GetCellValue("Sheet1", "D6"); got != "C33" {
				t.Errorf("assignment cell=%q", got)
			}
			if got, _ := book.GetCellValue("Sheet1", "D7"); got != "" {
				t.Errorf("unassigned employee cell=%q", got)
			}
			for row, want := range []string{name, "+cmd", "-1+2", "@SUM(A1:A2)", "Nhân viên 08 — Đội #1"} {
				cell := "C" + strconv.Itoa(row+6)
				cellType, err := book.GetCellType("Sheet1", cell)
				if err != nil || cellType == excelize.CellTypeFormula {
					t.Errorf("text %q cell type=%v err=%v", want, cellType, err)
				}
				if got, _ := book.GetCellValue("Sheet1", cell); got != want {
					t.Errorf("%s=%q want %q", cell, got, want)
				}
			}
		})
	}
}

func TestTesterEmptyMonthExportsWorkbookAndPermissionsStaySeparate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	for _, tc := range []struct {
		path string
		perm rbac.Permission
		want int
	}{
		{path: "/api/v1/rosterreport/months/2026/10/export", perm: rbac.Permission(rosterreport.PermRead), want: 403},
		{path: "/api/v1/rosterreport/months/2026/10/stats", perm: rbac.Permission(rosterreport.PermExport), want: 403},
		{path: "/api/v1/rosterreport/months/2026/13/export", perm: rbac.Permission(rosterreport.PermExport), want: 400},
	} {
		r := gin.New()
		r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		New(testService{}, auth, testerAuthz{allowed: tc.perm}).Register(r.Group("/api/v1"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s status=%d cache=%q want status=%d", tc.path, w.Code, w.Header().Get("Cache-Control"), tc.want)
		}
		if tc.want == 400 && !bytes.Contains(w.Body.Bytes(), []byte(`"error"`)) {
			t.Errorf("invalid period missing error envelope: %s", w.Body.String())
		}
	}

	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(testService{}, auth, testerAuthz{allowed: rbac.Permission(rosterreport.PermExport)}).Register(r.Group("/api/v1"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/rosterreport/months/2026/10/export", nil))
	if w.Code != 200 {
		t.Fatalf("empty month status=%d body=%s", w.Code, w.Body.String())
	}
	book, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, cell := range []string{"A1", "AH4"} {
		if got, err := book.GetCellValue("Sheet1", cell); err != nil || got == "" {
			t.Errorf("empty month cell %s=%q err=%v", cell, got, err)
		}
	}
}
