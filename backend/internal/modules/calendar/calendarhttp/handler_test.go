package calendarhttp

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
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

type fakeService struct {
	err   error
	calls []string
}

func (f *fakeService) CreateHoliday(context.Context, calendar.Holiday) (calendar.Holiday, error) {
	return calendar.Holiday{ID: "h"}, f.err
}
func (f *fakeService) UpdateHoliday(context.Context, calendar.Holiday) (calendar.Holiday, error) {
	return calendar.Holiday{}, f.err
}
func (f *fakeService) SuggestHolidays(context.Context, int) ([]calendar.Suggestion, error) {
	return nil, f.err
}
func (f *fakeService) DeleteHoliday(context.Context, string) error { return f.err }
func (f *fakeService) ListHolidays(context.Context, time.Time, time.Time) ([]calendar.Holiday, error) {
	return []calendar.Holiday{}, f.err
}
func (f *fakeService) Get(context.Context, int, int) (calendar.Month, error) {
	return calendar.Month{Year: 2026, Month: 10, Status: calendar.Draft}, f.err
}
func (f *fakeService) SetNormDays(context.Context, int, int, int) error { return f.err }
func (f *fakeService) Recompute(context.Context, int, int) error        { return f.err }
func (f *fakeService) Publish(context.Context, int, int, string) error {
	f.calls = append(f.calls, "publish")
	return f.err
}
func (f *fakeService) Lock(context.Context, int, int, string) error {
	f.calls = append(f.calls, "lock")
	return f.err
}
func (f *fakeService) Reopen(context.Context, int, int) error {
	f.calls = append(f.calls, "reopen")
	return f.err
}

type authz struct {
	allow bool
	seen  []rbac.Permission
}

func (a *authz) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	a.seen = append(a.seen, p)
	return a.allow, nil
}
func setup(f *fakeService, a *authz, logged bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		if logged {
			u := identity.User{ID: "user"}
			c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: u}))
		}
		c.Next()
	}
	csrf := func(c *gin.Context) { c.Next() }
	h := New(f, auth, csrf, a)
	h.Register(r.Group("/api/v1"))
	return r
}
func request(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	q := httptest.NewRequest(method, path, strings.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, q)
	return w
}
func TestRoutesAuthPermissionAndNoStore(t *testing.T) {
	f := &fakeService{}
	a := &authz{allow: true}
	r := setup(f, a, true)
	for _, tc := range []struct{ path, perm string }{{"/api/v1/calendar/holidays?year=2026", "calendar.list"}, {"/api/v1/calendar/months/2026/10", "calendar.read"}, {"/api/v1/calendar/months/2026/10/publish", "calendar.publish"}, {"/api/v1/calendar/months/2026/10/lock", "calendar.publish"}, {"/api/v1/calendar/months/2026/10/reopen", "calendar.publish"}} {
		w := request(r, "GET", tc.path, "")
		if strings.HasSuffix(tc.path, "publish") || strings.HasSuffix(tc.path, "lock") || strings.HasSuffix(tc.path, "reopen") {
			w = request(r, "POST", tc.path, "")
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s cache header=%q", tc.path, w.Header().Get("Cache-Control"))
		}
		if len(a.seen) == 0 || string(a.seen[len(a.seen)-1]) != tc.perm {
			t.Errorf("%s permission=%v", tc.path, a.seen)
		}
	}
	denied := setup(f, &authz{}, true)
	if w := request(denied, "POST", "/api/v1/calendar/months/2026/10/publish", ""); w.Code != http.StatusForbidden {
		t.Fatalf("denied status=%d", w.Code)
	}
	if w := request(setup(f, &authz{allow: true}, false), "GET", "/api/v1/calendar/holidays?year=2026", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", w.Code)
	}
}
func TestRouteErrorsAndBadInput(t *testing.T) {
	f := &fakeService{err: apperror.New(apperror.NotFound, "", calendar.ErrNotFound)}
	r := setup(f, &authz{allow: true}, true)
	if w := request(r, "DELETE", "/api/v1/calendar/holidays/missing", ""); w.Code != 404 {
		t.Fatalf("not found=%d", w.Code)
	}
	f.err = apperror.New(apperror.Conflict, "", calendar.ErrInvalidTransition)
	if w := request(r, "POST", "/api/v1/calendar/months/2026/10/lock", ""); w.Code != 409 {
		t.Fatalf("transition=%d", w.Code)
	}
	if w := request(r, "POST", "/api/v1/calendar/holidays", "{"); w.Code != 400 && w.Code != 422 {
		t.Fatalf("invalid body=%d", w.Code)
	}
	if w := request(r, "GET", "/api/v1/calendar/holidays?year=no", ""); w.Code != 400 && w.Code != 422 {
		t.Fatalf("invalid year=%d", w.Code)
	}
	if !errors.Is(f.err, calendar.ErrInvalidTransition) {
		t.Fatal("fixture")
	}
}
