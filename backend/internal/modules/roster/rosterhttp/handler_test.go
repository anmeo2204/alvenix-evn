package rosterhttp

import (
	"context"
	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeService struct{ err error }

func (f fakeService) MonthStatus(context.Context, int, int) (string, error) { return "draft", f.err }
func (f fakeService) NormDays(context.Context, int, int) (int, error)       { return 22, f.err }
func (f fakeService) GetMonth(context.Context, int, int) ([]roster.Assignment, []roster.OffDay, []roster.ShiftType, error) {
	return nil, nil, nil, f.err
}
func (f fakeService) Validate(context.Context, int, int) ([]roster.Violation, []roster.Violation, error) {
	return nil, nil, f.err
}
func (f fakeService) SetAssignment(context.Context, time.Time, string, string) error { return f.err }
func (f fakeService) ClearAssignment(context.Context, time.Time, string) error       { return f.err }
func (f fakeService) AddOffDay(context.Context, roster.OffDay) error                 { return f.err }
func (f fakeService) RemoveOffDay(context.Context, time.Time, string) error          { return f.err }
func (f fakeService) RequestSwap(context.Context, string, string, string, string) (roster.Swap, error) {
	return roster.Swap{}, f.err
}
func (f fakeService) Approve(context.Context, string, string) error { return f.err }
func (f fakeService) Reject(context.Context, string, string) error  { return f.err }
func (f fakeService) Cancel(context.Context, string, string) error  { return f.err }
func (f fakeService) List(context.Context, int, int, string) ([]roster.Swap, error) {
	return nil, f.err
}

type authz struct{ allow bool }

func (a authz) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	return a.allow, nil
}
func TestRoutesPermissionsErrorsAndNoStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	csrf := func(c *gin.Context) { c.Next() }
	for _, tc := range []struct {
		err   error
		allow bool
		want  int
	}{{nil, true, 200}, {nil, false, 403}, {roster.ErrSlotTaken, true, 409}, {roster.ErrOffDay, true, 400}, {roster.ErrNotFound, true, 404}} {
		r := gin.New()
		r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		New(fakeService{tc.err}, auth, csrf, authz{tc.allow}).Register(r.Group("/api/v1"))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/roster/months/2026/10", nil)
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("status=%d want %d body=%s", res.Code, tc.want, res.Body.String())
		}
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("no no-store header")
		}
	}
}
func TestMutationBindAndUnauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(fakeService{}, func(c *gin.Context) { httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil)) }, func(c *gin.Context) { c.Next() }, authz{true}).Register(r.Group("/api/v1"))
	req := httptest.NewRequest(http.MethodPut, "/api/v1/roster/assignments", strings.NewReader(`{"date":"2026-10-01","employee_id":"e","shift_code":"C11"}`))
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != 401 {
		t.Fatalf("status=%d", res.Code)
	}
}
func TestSwapRoutesPermissionAndErrorEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	for _, tc := range []struct {
		allow bool
		err   error
		want  int
	}{{false, nil, 403}, {true, roster.ErrSwapViolations, 409}, {true, roster.ErrSwapStale, 409}, {true, roster.ErrEmployeeBusy, 409}, {true, roster.ErrEmployeeInactive, 400}} {
		r := gin.New()
		r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		New(fakeService{err: tc.err}, auth, func(c *gin.Context) { c.Next() }, authz{tc.allow}).Register(r.Group("/api/v1"))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/roster/swaps", strings.NewReader(`{"assignment_id":"a","to_employee_id":"b","reason":"cover"}`))
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("status %d want %d body %s", res.Code, tc.want, res.Body.String())
		}
	}
}

func (f fakeService) ImportSchedule(context.Context, int, int, []roster.DayShifts) (roster.ImportResult, error) {
	return roster.ImportResult{}, f.err
}

func (f fakeService) ResetMonth(context.Context, int, int) error { return f.err }
