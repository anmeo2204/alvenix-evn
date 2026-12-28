package staffhttp

import (
	"context"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/platform/httpapi"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/staff"
)

type repo struct{ staff.Repository }

func (repo) Create(_ context.Context, e staff.Employee) (staff.Employee, error) {
	return staff.Employee{}, staff.ErrHRCodeExists
}
func (repo) ByID(context.Context, string) (staff.Employee, error) {
	return staff.Employee{}, staff.ErrNotFound
}
func (repo) Update(context.Context, string, staff.UpdateInput) (staff.Employee, error) {
	return staff.Employee{}, staff.ErrShortNameExists
}
func (repo) List(context.Context, staff.ListParams) (staff.ListResult, error) {
	return staff.ListResult{}, nil
}
func (repo) Deactivate(context.Context, string) error                         { return nil }
func (repo) ListActive(context.Context) ([]staff.Employee, error)             { return nil, nil }
func (repo) ByShortNames(context.Context, []string) ([]staff.Employee, error) { return nil, nil }

type authz struct{ allow bool }

func (a authz) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	return a.allow, nil
}
func TestRoutesAuthPermissionAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New(staff.NewService(repo{}), func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}, func(c *gin.Context) { c.Next() }, authz{allow: true})
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	h.Register(r.Group("/api/v1"))
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{{http.MethodGet, "/api/v1/staff/employees/no", "", http.StatusNotFound}, {http.MethodPost, "/api/v1/staff/employees", `{"hr_code":"x","full_name":"X","short_name":"x"}`, http.StatusConflict}, {http.MethodPut, "/api/v1/staff/employees/id", `{"hr_code":"h","full_name":"Name","short_name":"x"}`, http.StatusConflict}, {http.MethodPost, "/api/v1/staff/employees", `{}`, http.StatusBadRequest}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.want {
			t.Errorf("%s %s=%d want %d: %s", tc.method, tc.path, w.Code, tc.want, w.Body.String())
		}
	}
	denied := gin.New()
	denied.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(staff.NewService(repo{}), func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}, func(c *gin.Context) { c.Next() }, authz{}).Register(denied.Group("/api/v1"))
	w := httptest.NewRecorder()
	denied.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/staff/employees", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("denied status=%d", w.Code)
	}
	unauth := gin.New()
	unauth.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(staff.NewService(repo{}), func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() }, authz{allow: true}).Register(unauth.Group("/api/v1"))
	w = httptest.NewRecorder()
	unauth.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/staff/employees", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d", w.Code)
	}
}
