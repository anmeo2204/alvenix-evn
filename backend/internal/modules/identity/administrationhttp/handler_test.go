package administrationhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
)

const actor = "00000000-0000-4000-8000-000000000001"
const target = "00000000-0000-4000-8000-000000000002"

type repo struct {
	u           identity.AdministrationUser
	query       identity.UserQuery
	mutation    identity.UserMutation
	permissions []string
	hash        string
	failure     error
	calls       int
}

func (r *repo) ListUsers(_ context.Context, q identity.UserQuery) (identity.UserPage, error) {
	r.query = q
	return identity.UserPage{Items: []identity.AdministrationUser{r.u}, Pagination: identity.UserPagination{Page: q.Page, PerPage: q.PerPage, Total: 1, TotalPages: 1}}, r.failure
}
func (r *repo) AdministrationUser(context.Context, string) (identity.AdministrationUser, error) {
	return r.u, r.failure
}
func (r *repo) InAdministrationTx(ctx context.Context, _ string, p []string, fn func(identity.AdministrationTx) error) error {
	r.calls++
	r.permissions = p
	if r.failure != nil {
		return r.failure
	}
	return fn(r)
}
func (r *repo) User(context.Context, string) (identity.AdministrationUser, error) { return r.u, nil }
func (r *repo) Insert(_ context.Context, email, hash string) (identity.AdministrationUser, error) {
	r.hash = hash
	r.u.Email = email
	return r.u, nil
}
func (r *repo) Update(_ context.Context, _ string, in identity.UserMutation) (identity.AdministrationUser, error) {
	r.mutation = in
	return r.u, nil
}

type grants map[rbac.Permission]bool

type checker struct{ grants grants }

func (g checker) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	return g.grants[p], nil
}
func fixture(t *testing.T, permissions ...rbac.Permission) (*gin.Engine, *repo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := &repo{u: identity.AdministrationUser{ID: target, Email: "target@example.test", Active: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}
	g := grants{}
	for _, p := range permissions {
		g[p] = true
	}
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: actor}}))
		c.Next()
	}
	New(identity.NewAdministrationService(r), auth, func(c *gin.Context) { c.Next() }, checker{g}).Register(router.Group("/api/v1"))
	return router, r
}
func request(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	return w
}
func TestDirectPermissionMatrixAndValidationOrder(t *testing.T) {
	for _, tc := range []struct {
		method, path, body string
		permission         rbac.Permission
	}{{"GET", "/users", "", rbac.UsersRead}, {"GET", "/users/not-id", "", rbac.UsersRead}, {"POST", "/users", "{", rbac.UsersManage}, {"PATCH", "/users/not-id", "{", rbac.UsersManage}, {"PUT", "/users/not-id/password", "{", rbac.UsersCredentialsManage}, {"DELETE", "/users/not-id/sessions", "", rbac.UsersCredentialsManage}} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			router, r := fixture(t)
			w := request(router, tc.method, tc.path, tc.body)
			if w.Code != 403 || r.calls != 0 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-ID") == "" {
				t.Fatalf("denial %d %s", w.Code, w.Body.String())
			}
		})
	}
	for _, tc := range []struct {
		permission rbac.Permission
		body       string
	}{{rbac.UsersManage, `{"email":null,"active":false}`}, {rbac.UsersCredentialsManage, `{"email":"new@example.test","active":"bad"}`}} {
		router, _ := fixture(t, tc.permission)
		if w := request(router, "PATCH", "/users/not-id", tc.body); w.Code != 403 {
			t.Fatalf("mixed PATCH=%d %s", w.Code, w.Body.String())
		}
	}
}
func TestAdministrationResponsesAndWriteAllowlist(t *testing.T) {
	router, r := fixture(t, rbac.UsersRead, rbac.UsersManage, rbac.UsersCredentialsManage)
	secret := "a long password 🔐 123"
	w := request(router, "POST", "/users", `{"email":" NEW@EXAMPLE.TEST ","password":"`+secret+`","roles":["admin"],"permissions":["roles.manage"],"active":false,"management_protected":true,"password_hash":"evil"}`)
	if w.Code != 201 || r.u.Email != "new@example.test" || r.hash == "evil" {
		t.Fatalf("create=%d %s", w.Code, w.Body.String())
	}
	if ok, err := identity.VerifyPassword(r.hash, secret); !ok || err != nil {
		t.Fatal("password was altered")
	}
	var response struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response.Data) != 6 || response.Data["active"] != true || response.Data["management_protected"] != false || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("response=%s", w.Body.String())
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{{"GET", "/users", "", 200}, {"GET", "/users/" + target, "", 200}, {"PATCH", "/users/" + target, `{"email":" Target@Example.Test ","active":true}`, 200}, {"PUT", "/users/" + target + "/password", `{"password":"` + secret + `"}`, 204}, {"DELETE", "/users/" + target + "/sessions", "", 204}, {"PATCH", "/users/" + target, `{}`, 400}, {"PATCH", "/users/" + target, `{"active":null}`, 400}, {"POST", "/users", `{"email":"valid@example.test","password":"short"}`, 400}, {"GET", "/users?page=-1", "", 400}, {"GET", "/users?page=%zz", "", 400}} {
		t.Run(tc.method+tc.path+tc.body, func(t *testing.T) {
			w := request(router, tc.method, tc.path, tc.body)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.status == 204 && w.Body.Len() != 0 {
				t.Fatal("204 body")
			}
		})
	}
}
func TestAdministrationSelfAndProtectedRules(t *testing.T) {
	for _, protected := range []bool{false, true} {
		for _, tc := range []struct {
			method, suffix, body string
			selfStatus           int
		}{{"PATCH", "", `{"active":false}`, 403}, {"PUT", "/password", `{"password":"fifteen characters password"}`, 403}, {"DELETE", "/sessions", "", 204}} {
			router, r := fixture(t, rbac.UsersManage, rbac.UsersCredentialsManage)
			r.u.ID = actor
			r.u.ManagementProtected = protected
			w := request(router, tc.method, "/users/"+actor+tc.suffix, tc.body)
			want := tc.selfStatus
			if protected {
				want = 403
			}
			if w.Code != want {
				t.Fatalf("self/protected=%d want %d", w.Code, want)
			}
		}
	}
}
func TestAdministrationFailureSanitization(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{identity.ErrEmailExists, 409}, {identity.ErrNotFound, 404}, {errors.New("SECRET SQL password_hash"), 500}} {
		router, r := fixture(t, rbac.UsersManage)
		r.failure = tc.err
		w := request(router, "POST", "/users", `{"email":"valid@example.test","password":"fifteen characters password"}`)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), "password_hash") {
			t.Fatalf("failure=%d %s", w.Code, w.Body.String())
		}
	}
}

func TestPasswordUnicodeAndByteBoundariesThroughHTTP(t *testing.T) {
	for _, tc := range []struct {
		password string
		want     int
	}{{strings.Repeat("é", 14), 400}, {strings.Repeat("é", 15), 204}, {strings.Repeat("a", 128), 204}, {strings.Repeat("a", 129), 400}, {strings.Repeat("🔐", 33), 400}} {
		router, _ := fixture(t, rbac.UsersCredentialsManage)
		body, _ := json.Marshal(map[string]string{"password": tc.password})
		w := request(router, "PUT", "/users/"+target+"/password", string(body))
		if w.Code != tc.want {
			t.Fatalf("password boundary bytes=%d status=%d", len(tc.password), w.Code)
		}
	}
}
