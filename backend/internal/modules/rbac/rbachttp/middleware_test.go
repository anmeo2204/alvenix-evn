package rbachttp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
)

const (
	origin   = "https://app.example.test"
	userID   = "11111111-1111-4111-8111-111111111111"
	otherID  = "22222222-2222-4222-8222-222222222222"
	secretDB = "SECRET-DRIVER-TEXT select password_hash from users"
)

var (
	sessionToken = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	csrfToken    = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
)

// sessionRepo embeds a nil identity.Repository: only SessionByHash is used by
// Auth(), so any other call would panic and fail the test.
type sessionRepo struct{ identity.Repository }

func (sessionRepo) SessionByHash(_ context.Context, h [32]byte) (identity.Session, error) {
	if h != sha256.Sum256([]byte(sessionToken)) {
		return identity.Session{}, identity.ErrNotFound
	}
	return identity.Session{
		User: identity.User{ID: userID, Email: "user@example.com"}, Active: true,
		ExpiresAt: time.Now().Add(time.Hour), CSRFToken: csrfToken,
	}, nil
}

// recorder is a fake Authorizer.
type recorder struct {
	users []string
	perms []rbac.Permission
	allow bool
	err   error
}

func (r *recorder) HasPermission(_ context.Context, id string, p rbac.Permission) (bool, error) {
	r.users, r.perms = append(r.users, id), append(r.perms, p)
	return r.allow, r.err
}

type roleChecker struct {
	userRoles map[string][]string
	rolePerms map[string][]rbac.Permission
}

func (c roleChecker) UserHasPermission(_ context.Context, id string, name rbac.Permission) (bool, error) {
	for _, role := range c.userRoles[id] {
		for _, p := range c.rolePerms[role] {
			if p == name {
				return true, nil
			}
		}
	}
	return false, nil
}

type fixture struct {
	router  *gin.Engine
	logs    *bytes.Buffer
	handled int
}

// newFixture builds a test-only router. Routes:
//
//	POST /chain  Auth -> CSRF -> RequirePermission -> handler
//	GET  /read   Auth -> RequirePermission -> handler
//	GET  /bare   RequirePermission -> handler (no Auth, so no principal)
func newFixture(authz Authorizer) *fixture {
	gin.SetMode(gin.TestMode)
	f := &fixture{logs: new(bytes.Buffer)}
	auth := identityhttp.New(identity.NewService(sessionRepo{}, time.Hour), origin, false, nil)
	handler := func(c *gin.Context) { f.handled++; httpapi.Success(c, http.StatusOK, gin.H{"ok": true}) }
	f.router = gin.New()
	f.router.Use(httpapi.Middleware(slog.New(slog.NewJSONHandler(f.logs, nil))))
	f.router.POST("/chain", auth.Auth(), auth.CSRF(), RequirePermission(authz, rbac.ContentUpdate), handler)
	f.router.GET("/read", auth.Auth(), RequirePermission(authz, rbac.ContentRead), handler)
	f.router.GET("/bare", RequirePermission(authz, rbac.ContentRead), handler)
	return f
}

type options struct {
	cookie bool
	csrf   string
	origin string
	body   string
	header http.Header
}

func (f *fixture) do(method, target string, o options) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(o.body))
	if o.cookie {
		req.AddCookie(&http.Cookie{Name: identityhttp.CookieName, Value: sessionToken})
	}
	if o.csrf != "" {
		req.Header.Set("X-CSRF-Token", o.csrf)
	}
	if o.origin != "" {
		req.Header.Set("Origin", o.origin)
	}
	for k, v := range o.header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func valid() options { return options{cookie: true, csrf: csrfToken, origin: origin} }

type envelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

func requireError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) envelope {
	t.Helper()
	var body envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not an error envelope: %q", rec.Body.String())
	}
	if rec.Code != status || body.Error.Code != code || body.RequestID == "" || body.RequestID != rec.Header().Get("X-Request-ID") {
		t.Fatalf("status=%d envelope=%+v header id=%q", rec.Code, body, rec.Header().Get("X-Request-ID"))
	}
	return body
}

func TestNoPrincipalIs401AndNothingRuns(t *testing.T) {
	authz := &recorder{allow: true}
	f := newFixture(authz)
	requireError(t, f.do("GET", "/bare", options{}), 401, "UNAUTHORIZED")
	if f.handled != 0 || len(authz.users) != 0 {
		t.Fatalf("handled=%d authorizer calls=%d", f.handled, len(authz.users))
	}
}

func TestRealAuthWithoutSessionIs401(t *testing.T) {
	authz := &recorder{allow: true}
	f := newFixture(authz)
	requireError(t, f.do("GET", "/read", options{}), 401, "UNAUTHORIZED")
	bad := options{cookie: false, csrf: csrfToken, origin: origin, header: http.Header{"Cookie": {identityhttp.CookieName + "=" + strings.Repeat("A", 43)}}}
	requireError(t, f.do("GET", "/read", bad), 401, "UNAUTHORIZED")
	requireError(t, f.do("POST", "/chain", options{csrf: csrfToken, origin: origin}), 401, "UNAUTHORIZED")
	if f.handled != 0 || len(authz.users) != 0 {
		t.Fatalf("handled=%d authorizer calls=%d", f.handled, len(authz.users))
	}
}

func TestMissingPermissionIs403(t *testing.T) {
	authz := &recorder{allow: false}
	f := newFixture(authz)
	rec := f.do("GET", "/read", valid())
	body := requireError(t, rec, 403, "FORBIDDEN")
	if body.Error.Message != "Forbidden" {
		t.Fatalf("message = %q, want the default", body.Error.Message)
	}
	if f.handled != 0 {
		t.Fatal("handler ran without permission")
	}
	if len(authz.users) != 1 || authz.users[0] != userID || authz.perms[0] != rbac.ContentRead {
		t.Fatalf("authorizer saw users=%v perms=%v", authz.users, authz.perms)
	}
}

func TestPermissionViaAnyOneOfSeveralRolesIs200(t *testing.T) {
	checker := roleChecker{
		userRoles: map[string][]string{userID: {"first", "second", "third"}},
		rolePerms: map[string][]rbac.Permission{
			"first": {rbac.RolesRead}, "second": {rbac.ContentRead}, "third": {rbac.UsersRolesRead},
		},
	}
	f := newFixture(rbac.NewAuthorizationService(checker))
	if rec := f.do("GET", "/read", valid()); rec.Code != 200 || f.handled != 1 {
		t.Fatalf("status=%d handled=%d body=%s", rec.Code, f.handled, rec.Body.String())
	}
	// ContentUpdate is in none of the roles.
	requireError(t, f.do("POST", "/chain", valid()), 403, "FORBIDDEN")
	if f.handled != 1 {
		t.Fatal("handler ran without permission")
	}
	// A user without roles has nothing: no default permission.
	checker.userRoles = nil
	f = newFixture(rbac.NewAuthorizationService(checker))
	requireError(t, f.do("GET", "/read", valid()), 403, "FORBIDDEN")
}

func TestServiceErrorFailsClosedWithoutLeak(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code: "23505", ConstraintName: "some_constraint", Message: secretDB,
		Detail: secretDB, Hint: secretDB, Where: secretDB, TableName: "users", ColumnName: "password_hash",
	}
	for name, cause := range map[string]error{
		"pg error":    fmt.Errorf("check permission: %w", pgErr),
		"plain error": errors.New(secretDB),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(&recorder{allow: true, err: cause}) // allow=true must not matter
			rec := f.do("GET", "/read", valid())
			body := requireError(t, rec, 500, "INTERNAL_ERROR")
			if body.Error.Message != "Internal server error" || f.handled != 0 {
				t.Fatalf("message=%q handled=%d", body.Error.Message, f.handled)
			}
			for _, leak := range []string{"SECRET", "select", "password_hash", "users", "23505", "some_constraint"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Fatalf("response leaks %q: %s", leak, rec.Body.String())
				}
			}
			logs := f.logs.String()
			for _, leak := range []string{"SECRET", "select", "password_hash", userID, sessionToken, csrfToken} {
				if strings.Contains(logs, leak) {
					t.Fatalf("log leaks %q: %s", leak, logs)
				}
			}
			if name == "pg error" {
				for _, want := range []string{`"cause_type":"*pgconn.PgError"`, `"sqlstate":"23505"`, `"constraint":"some_constraint"`} {
					if !strings.Contains(logs, want) {
						t.Fatalf("log lacks diagnostic %s: %s", want, logs)
					}
				}
			}
		})
	}
}

func TestConstructionPanicsOnlyForNonCatalogPermission(t *testing.T) {
	for _, def := range rbac.Catalog() {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("RequirePermission(%q) panicked: %v", def.Name, r)
				}
			}()
			if RequirePermission(&recorder{}, def.Name) == nil {
				t.Errorf("RequirePermission(%q) returned nil", def.Name)
			}
		}()
	}
	for _, bad := range []rbac.Permission{"", "content.archive", "Content.Read", "*", "content.read "} {
		func() {
			defer func() {
				r := recover()
				if r == nil {
					t.Errorf("RequirePermission(%q) did not panic", bad)
					return
				}
				if msg, _ := r.(string); !strings.Contains(msg, "not in the catalog") {
					t.Errorf("unexpected panic value %v", r)
				}
			}()
			RequirePermission(&recorder{}, bad)
		}()
	}
}

func TestUserIDComesOnlyFromPrincipal(t *testing.T) {
	authz := &recorder{allow: true}
	f := newFixture(authz)
	hostile := options{
		cookie: true, csrf: csrfToken, origin: origin,
		body:   fmt.Sprintf(`{"user_id":%q,"id":%q}`, otherID, otherID),
		header: http.Header{"X-User-Id": {otherID}, "User-Id": {otherID}, "Authorization": {"Bearer " + otherID}},
	}
	if rec := f.do("GET", "/read?user_id="+otherID+"&id="+otherID, hostile); rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	if rec := f.do("POST", "/chain?user_id="+otherID, hostile); rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	if len(authz.users) != 2 || authz.users[0] != userID || authz.users[1] != userID {
		t.Fatalf("authorizer saw %v, want only the principal id %s", authz.users, userID)
	}
}

func TestOrderAuthThenCSRFThenPermission(t *testing.T) {
	authz := &recorder{allow: true}
	f := newFixture(authz)
	for name, o := range map[string]options{
		"missing csrf": {cookie: true, origin: origin},
		"wrong csrf":   {cookie: true, csrf: strings.Repeat("x", 43), origin: origin},
		"bad origin":   {cookie: true, csrf: csrfToken, origin: "https://evil.example.test"},
		"no origin":    {cookie: true, csrf: csrfToken},
	} {
		t.Run(name, func(t *testing.T) {
			rec := f.do("POST", "/chain", o)
			requireError(t, rec, 403, "FORBIDDEN")
			if len(authz.users) != 0 || f.handled != 0 {
				t.Fatalf("authorization consulted before CSRF: calls=%d handled=%d", len(authz.users), f.handled)
			}
		})
	}
	// A valid request passes CSRF and then reaches authorization.
	if rec := f.do("POST", "/chain", valid()); rec.Code != 200 || len(authz.users) != 1 || f.handled != 1 {
		t.Fatalf("status=%d calls=%d handled=%d", rec.Code, len(authz.users), f.handled)
	}
	// Allowed by CSRF but denied by permission: 403 after the service was asked.
	authz.allow = false
	requireError(t, f.do("POST", "/chain", valid()), 403, "FORBIDDEN")
	if len(authz.users) != 2 || f.handled != 1 {
		t.Fatalf("calls=%d handled=%d", len(authz.users), f.handled)
	}
}
