package identityhttp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/platform/httpapi"
)

type testRepo struct {
	user     identity.UserRecord
	sessions map[[32]byte]identity.Session
	failure  error
	hashErr  error // returned by UpdatePasswordHash
}

func (r *testRepo) CreateUser(_ context.Context, u identity.UserRecord) error { r.user = u; return nil }
func (r *testRepo) UserByEmail(_ context.Context, email string) (identity.UserRecord, error) {
	if r.failure != nil {
		return identity.UserRecord{}, r.failure
	}
	if email != r.user.Email {
		return identity.UserRecord{}, identity.ErrNotFound
	}
	return r.user, nil
}
func (r *testRepo) ReplaceSession(_ context.Context, s *identity.Session, old *[32]byte) error {
	if r.failure != nil {
		return r.failure
	}
	if old != nil {
		delete(r.sessions, *old)
	}
	r.sessions[s.TokenHash] = *s
	return nil
}
func (r *testRepo) SessionByHash(_ context.Context, h [32]byte) (identity.Session, error) {
	if r.failure != nil {
		return identity.Session{}, r.failure
	}
	s, ok := r.sessions[h]
	if !ok {
		return s, identity.ErrNotFound
	}
	s.Active = r.user.Active
	return s, nil
}
func (r *testRepo) DeleteSession(_ context.Context, h [32]byte) error {
	if r.failure != nil {
		return r.failure
	}
	delete(r.sessions, h)
	return nil
}
func (r *testRepo) CleanupSessions(context.Context) (int64, error) { return 0, r.failure }

type fixture struct {
	router  *gin.Engine
	handler *Handler
	repo    *testRepo
	logs    *bytes.Buffer
}

func setup(t *testing.T, secure bool) fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	hash, err := identity.HashPassword("test-only password 123!")
	if err != nil {
		t.Fatal(err)
	}
	repo := &testRepo{user: identity.UserRecord{User: identity.User{ID: "test-user", Email: "user@example.com"}, PasswordHash: hash, Active: true}, sessions: make(map[[32]byte]identity.Session)}
	service := identity.NewService(repo, 24*time.Hour)
	h := New(service, "https://app.example.test", secure, emptyPermissions{})
	logs := new(bytes.Buffer)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewJSONHandler(logs, nil))), h.NoStore)
	router.SetTrustedProxies(nil)
	h.Register(router.Group("/api/v1"))
	// Test-only mutation checks principal propagation and CSRF reuse.
	router.POST("/api/v1/other", h.Auth(), h.CSRF(), func(c *gin.Context) {
		p, ok := identity.PrincipalFromContext(c.Request.Context())
		if !ok || p.User.ID != "test-user" {
			t.Fatal("principal unavailable")
		}
		httpapi.Success(c, 204, nil)
	})
	return fixture{router, h, repo, logs}
}
func (f fixture) request(method, path, body, origin, csrf string, cookie *http.Cookie, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = ip + ":1234"
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, req)
	return response
}
func (f fixture) login(t *testing.T) (*http.Cookie, string) {
	t.Helper()
	r := f.request("POST", "/api/v1/auth/login", `{"email":" USER@Example.com ","password":"test-only password 123!"}`, "https://app.example.test", "", nil, "192.0.2.1")
	if r.Code != 200 {
		t.Fatalf("login status=%d", r.Code)
	}
	var body struct {
		Data struct {
			User identity.User `json:"user"`
			CSRF string        `json:"csrf_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	cookies := r.Result().Cookies()
	if len(cookies) != 1 || body.Data.CSRF == "" || body.Data.User.Email != "user@example.com" {
		t.Fatal("invalid login response")
	}
	if strings.Contains(r.Body.String(), cookies[0].Value) || strings.Contains(r.Body.String(), "password_hash") {
		t.Fatal("session token/hash exposed in JSON")
	}
	return cookies[0], body.Data.CSRF
}
func requireStatus(t *testing.T, r *httptest.ResponseRecorder, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("status=%d want=%d body=%s", r.Code, want, r.Body.String())
	}
	if strings.Contains(r.Body.String(), "SQL-secret") {
		t.Fatal("internal failure leaked")
	}
}

func TestLoginMeLogout(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(strconv.FormatBool(secure), func(t *testing.T) {
			f := setup(t, secure)
			cookie, csrf := f.login(t)
			if !cookie.HttpOnly || cookie.Secure != secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" || cookie.MaxAge < 86398 || cookie.MaxAge > 86400 {
				t.Fatal("unsafe cookie attributes")
			}
			stored := f.repo.sessions[sha256.Sum256([]byte(cookie.Value))]
			if !cookie.Expires.Equal(stored.ExpiresAt) || len(cookie.Value) != 43 || len(csrf) != 43 {
				t.Fatal("cookie/session expiration or token entropy mismatch")
			}
			me := f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1")
			requireStatus(t, me, 200)
			if !strings.Contains(me.Body.String(), csrf) || me.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("me contract mismatch")
			}
			// Middleware is reusable outside auth routes.
			mutation := f.request("POST", "/api/v1/other", "", "https://app.example.test", csrf, cookie, "192.0.2.1")
			requireStatus(t, mutation, 204)
			out := f.request("POST", "/api/v1/auth/logout", "", "https://app.example.test", csrf, cookie, "192.0.2.1")
			requireStatus(t, out, 204)
			if out.Body.Len() != 0 || out.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("logout must have no body and no-store")
			}
			expired := out.Result().Cookies()[0]
			if expired.Value != "" || expired.MaxAge != -1 || !expired.Expires.Before(time.Now()) || expired.Path != cookie.Path || expired.Domain != cookie.Domain || expired.Secure != cookie.Secure || expired.HttpOnly != cookie.HttpOnly || expired.SameSite != cookie.SameSite {
				t.Fatal("logout cookie not correctly expired")
			}
			requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1"), 401)
			for _, secret := range []string{cookie.Value, csrf, "test-only password 123!", f.repo.user.PasswordHash} {
				if strings.Contains(f.logs.String(), secret) {
					t.Fatal("secret exposed in logs")
				}
			}
		})
	}
}
func TestLoginFailuresAndSessionState(t *testing.T) {
	f := setup(t, false)
	var previous string
	for i, tc := range []struct {
		email, password string
		active          bool
	}{
		{"missing@example.com", "test-only password 123!", true},
		{"user@example.com", "wrong-password", true},
		{"user@example.com", "test-only password 123!", false},
	} {
		f.repo.user.Active = tc.active
		r := f.request("POST", "/api/v1/auth/login", fmt.Sprintf(`{"email":%q,"password":%q}`, tc.email, tc.password), "https://app.example.test", "", nil, fmt.Sprintf("192.0.2.%d", i+1))
		requireStatus(t, r, 401)
		if len(r.Result().Cookies()) != 0 || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("failed login must not issue cookie")
		}
		var body struct {
			Error map[string]any `json:"error"`
		}
		json.Unmarshal(r.Body.Bytes(), &body)
		message := body.Error["message"].(string)
		if previous != "" && previous != message {
			t.Fatal("login reveals account state")
		}
		previous = message
	}
	f.repo.user.Active = true
	cookie, _ := f.login(t)
	f.repo.user.Active = false
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1"), 401)
	f.repo.user.Active = true
	h := sha256.Sum256([]byte(cookie.Value))
	s := f.repo.sessions[h]
	s.ExpiresAt = time.Now().Add(-time.Second)
	f.repo.sessions[h] = s
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1"), 401)
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", nil, "192.0.2.1"), 401)
	f.repo.failure = errors.New("SQL-secret password")
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1"), 500)
	requireStatus(t, f.request("POST", "/api/v1/auth/login", `{"email":"user@example.com","password":"wrong-password"}`, "https://app.example.test", "", nil, "192.0.2.1"), 500)
	if strings.Contains(f.logs.String(), "SQL-secret") {
		t.Fatal("database error logged unsafely")
	}
}
func TestCSRFAndOrigin(t *testing.T) {
	f := setup(t, false)
	cookie, csrf := f.login(t)
	for _, tc := range []struct{ origin, token string }{
		{"https://app.example.test", ""},
		{"https://app.example.test", "wrong"},
		{"https://app.example.test", strings.Repeat("x", 43)},
		{"https://evil.example", csrf},
		{"https://app.example.test.evil.example", csrf},
		{"null", csrf},
		{"", csrf},
	} {
		requireStatus(t, f.request("POST", "/api/v1/auth/logout", "", tc.origin, tc.token, cookie, "192.0.2.1"), 403)
	}
	if len(f.repo.sessions) != 1 {
		t.Fatal("invalid CSRF revoked session")
	}
	// Missing Origin may use a valid same-origin Referer.
	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req.AddCookie(cookie)
	req.Header.Set("Referer", "https://app.example.test/page?x=1")
	req.Header.Set("X-CSRF-Token", csrf)
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, req)
	requireStatus(t, response, 204)
	for _, tc := range []struct {
		origin, referer string
		status          int
	}{
		{"https://evil.example", "https://app.example.test/page", 403},
		{"", "", 403}, {"null", "https://app.example.test/page", 403},
		{"https://app.example.test/path", "", 403},
		{"https://app.example.test:443", "", 401},
		{"", "https://app.example.test/page", 401},
	} {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"nobody@example.com","password":"wrong-password"}`))
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.referer != "" {
			req.Header.Set("Referer", tc.referer)
		}
		req.Header.Set("X-Forwarded-Host", "app.example.test")
		req.Host = "evil.example"
		response := httptest.NewRecorder()
		f.router.ServeHTTP(response, req)
		requireStatus(t, response, tc.status)
	}
}
func TestFixationAndRateLimit(t *testing.T) {
	f := setup(t, false)
	old, _ := f.login(t)
	r := f.request("POST", "/api/v1/auth/login", `{"email":"user@example.com","password":"test-only password 123!"}`, "https://app.example.test", "", old, "192.0.2.1")
	requireStatus(t, r, 200)
	if len(f.repo.sessions) != 1 || r.Result().Cookies()[0].Value == old.Value {
		t.Fatal("existing session not replaced")
	}
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", old, "192.0.2.1"), 401)
	// Email limit aggregates different IPs and case/whitespace variants.
	f = setup(t, false)
	for i := 0; i < 6; i++ {
		r := f.request("POST", "/api/v1/auth/login", `{"email":" USER@Example.com ","password":"incorrect"}`, "https://app.example.test", "", nil, fmt.Sprintf("192.0.2.%d", i+1))
		if i < 5 {
			requireStatus(t, r, 401)
		} else {
			requireStatus(t, r, 429)
			if r.Header().Get("Retry-After") == "" || !strings.Contains(r.Body.String(), "RATE_LIMITED") {
				t.Fatal("rate limit contract missing")
			}
		}
	}
	// IP limit ignores forged X-Forwarded-For even as emails vary.
	f = setup(t, false)
	for i := 0; i < 21; i++ {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(fmt.Sprintf(`{"email":"user%d@example.com","password":"wrong"}`, i)))
		req.RemoteAddr = "192.0.2.1:1234"
		req.Header.Set("Origin", "https://app.example.test")
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		r := httptest.NewRecorder()
		f.router.ServeHTTP(r, req)
		if i < 20 {
			requireStatus(t, r, 401)
		} else {
			requireStatus(t, r, 429)
		}
	}
}

type rejectedGeneration struct{ *testRepo }

func (r rejectedGeneration) ReplaceSession(context.Context, *identity.Session, *[32]byte) error {
	return identity.ErrNotFound
}
func TestLoginGenerationMismatchHasNoCookieOrDisclosure(t *testing.T) {
	f := setup(t, false)
	f.handler.service = identity.NewService(rejectedGeneration{f.repo}, time.Hour)
	response := f.request("POST", "/api/v1/auth/login", `{"email":"user@example.com","password":"test-only password 123!"}`, "https://app.example.test", "", nil, "127.0.0.1")
	if response.Code != 401 || len(response.Result().Cookies()) != 0 || strings.Contains(response.Body.String(), "generation") || len(f.repo.sessions) != 0 {
		t.Fatalf("fenced login=%d %s", response.Code, response.Body.String())
	}
}

func (r *testRepo) UpdatePasswordHash(_ context.Context, _, old, new string) error {
	if r.hashErr != nil {
		return r.hashErr
	}
	if r.user.PasswordHash == old {
		r.user.PasswordHash = new
	}
	return nil
}

func (r *testRepo) ChangePassword(_ context.Context, _, old, new string, _ [32]byte) error {
	if r.user.PasswordHash != old {
		return identity.ErrNotFound
	}
	r.user.PasswordHash = new
	return nil
}

func (r *testRepo) UpdateDisplayName(_ context.Context, _, name string) error {
	r.user.DisplayName = name
	return nil
}

func (r *testRepo) SetAvatar(context.Context, string, string, []byte) error { return nil }
func (r *testRepo) DeleteAvatar(context.Context, string) error              { return nil }
func (r *testRepo) Avatar(context.Context, string) (identity.Avatar, error) {
	return identity.Avatar{}, identity.ErrNotFound
}
