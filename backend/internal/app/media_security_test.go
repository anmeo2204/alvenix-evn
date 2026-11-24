package app

import (
	"context"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/mediahttp"
	"golang-core/backend/internal/modules/rbac"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMediaActualSessionCSRFPermissionOrder(t *testing.T) {
	hash, e := identity.HashPassword(authTestPassword)
	if e != nil {
		t.Fatal(e)
	}
	repo := &authTestIdentityRepo{user: identity.UserRecord{User: identity.User{ID: "test-user", Email: authTestEmail}, PasswordHash: hash, Active: true}, sessions: make(map[[32]byte]identity.Session)}
	auth := identityhttp.New(identity.NewService(repo, time.Hour), authTestOrigin, false, nil)
	checker := &catChecker{}
	upload := mediahttp.New(nil, auth.Auth(), auth.CSRF(), rbac.NewAuthorizationService(checker))
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), pingFunc(func(context.Context) error { return nil }), time.Second, auth, nil, upload)
	cookie, token := authTestFixture{router: router}.login(t)
	for _, tc := range []struct {
		name         string
		cookie       *http.Cookie
		origin, csrf string
		want, calls  int
	}{
		{"no session", nil, authTestOrigin, token, 401, 0}, {"missing csrf", cookie, authTestOrigin, "", 403, 0}, {"wrong csrf", cookie, authTestOrigin, "wrong", 403, 0}, {"foreign origin", cookie, "https://evil.test", token, 403, 0}, {"missing origin", cookie, "", token, 403, 0}, {"permission denied", cookie, authTestOrigin, token, 403, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checker.calls = 0
			req := httptest.NewRequest("POST", "/api/v1/media", strings.NewReader("malformed"))
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-CSRF-Token", tc.csrf)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			requireAuthTestStatus(t, w, tc.want)
			requireAuthTestNoStore(t, w)
			if checker.calls != tc.calls {
				t.Fatalf("authorizer called %d times", checker.calls)
			}
		})
	}
	checker.roles = []authTestRole{authzRole("uploader", rbac.MediaUpload)}
	req := httptest.NewRequest("POST", "/api/v1/media", strings.NewReader("malformed"))
	req.AddCookie(cookie)
	req.Header.Set("Origin", authTestOrigin)
	req.Header.Set("X-CSRF-Token", token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	requireAuthTestError(t, w, 400, "VALIDATION_ERROR")
}

func TestMediaLibraryActualSessionCSRFPermissionOrder(t *testing.T) {
	hash, e := identity.HashPassword(authTestPassword)
	if e != nil {
		t.Fatal(e)
	}
	repo := &authTestIdentityRepo{user: identity.UserRecord{User: identity.User{ID: "test-user", Email: authTestEmail}, PasswordHash: hash, Active: true}, sessions: make(map[[32]byte]identity.Session)}
	auth := identityhttp.New(identity.NewService(repo, time.Hour), authTestOrigin, false, nil)
	checker := &catChecker{}
	handler := mediahttp.New(nil, auth.Auth(), auth.CSRF(), rbac.NewAuthorizationService(checker)).WithLibrary(media.NewLibrary(nil, nil))
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), pingFunc(func(context.Context) error { return nil }), time.Second, auth, nil, handler)
	cookie, token := authTestFixture{router: router}.login(t)
	for _, path := range []string{"/api/v1/media/11111111-1111-4111-8111-111111111111/publish", "/api/v1/media/11111111-1111-4111-8111-111111111111/unpublish", "/api/v1/media/folders"} {
		for _, tc := range []struct {
			name        string
			session     bool
			csrf        string
			want, calls int
		}{{"anonymous", false, token, 401, 0}, {"missing csrf", true, "", 403, 0}, {"denied", true, token, 403, 1}} {
			t.Run(path+tc.name, func(t *testing.T) {
				checker.calls = 0
				req := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
				if tc.session {
					req.AddCookie(cookie)
				}
				req.Header.Set("Origin", authTestOrigin)
				req.Header.Set("X-CSRF-Token", tc.csrf)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				requireAuthTestStatus(t, w, tc.want)
				requireAuthTestNoStore(t, w)
				if checker.calls != tc.calls {
					t.Fatalf("authorizer calls %d", checker.calls)
				}
			})
		}
	}

	for _, tc := range []struct {
		name, origin, csrf string
		session            bool
		want, calls        int
	}{
		{"anonymous", authTestOrigin, token, false, 401, 0},
		{"missing csrf", authTestOrigin, "", true, 403, 0},
		{"foreign origin", "https://evil.test", token, true, 403, 0},
		{"missing origin", "", token, true, 403, 0},
		{"permission denied", authTestOrigin, token, true, 403, 1},
	} {
		t.Run("delete/"+tc.name, func(t *testing.T) {
			checker.calls = 0
			req := httptest.NewRequest("DELETE", "/api/v1/media/11111111-1111-4111-8111-111111111111", nil)
			if tc.session {
				req.AddCookie(cookie)
			}
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-CSRF-Token", tc.csrf)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			requireAuthTestStatus(t, w, tc.want)
			requireAuthTestNoStore(t, w)
			if checker.calls != tc.calls {
				t.Fatalf("authorizer calls %d", checker.calls)
			}
		})
	}
}
