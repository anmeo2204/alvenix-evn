package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
)

const (
	authTestOrigin   = "https://app.example.test"
	authTestEmail    = "user@example.com"
	authTestPassword = "test-only password 123!"
	authTestBody     = `{"title":"Hello","slug":"hello","body":"World","status":"draft"}`
)

// authTestIdentityRepo is a minimal in-memory identity.Repository.
type authTestIdentityRepo struct {
	user     identity.UserRecord
	sessions map[[32]byte]identity.Session
}

func (r *authTestIdentityRepo) CreateUser(_ context.Context, u identity.UserRecord) error {
	r.user = u
	return nil
}
func (r *authTestIdentityRepo) UserByEmail(_ context.Context, email string) (identity.UserRecord, error) {
	if email != r.user.Email {
		return identity.UserRecord{}, identity.ErrNotFound
	}
	return r.user, nil
}
func (r *authTestIdentityRepo) ReplaceSession(_ context.Context, s identity.Session, old *[32]byte) error {
	if old != nil {
		delete(r.sessions, *old)
	}
	r.sessions[s.TokenHash] = s
	return nil
}
func (r *authTestIdentityRepo) SessionByHash(_ context.Context, h [32]byte) (identity.Session, error) {
	s, ok := r.sessions[h]
	if !ok {
		return s, identity.ErrNotFound
	}
	s.Active = r.user.Active
	return s, nil
}
func (r *authTestIdentityRepo) DeleteSession(_ context.Context, h [32]byte) error {
	delete(r.sessions, h)
	return nil
}
func (r *authTestIdentityRepo) CleanupSessions(context.Context) (int64, error) { return 0, nil }

// authTestContentRepo is a minimal in-memory content.Repository.
type authTestContentRepo struct{ items []content.Content }

func (r *authTestContentRepo) Create(_ context.Context, c content.Content) (content.Content, error) {
	c.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.items)+1)
	c.CreatedAt = time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	c.UpdatedAt = c.CreatedAt
	r.items = append(r.items, c)
	return c, nil
}
func (r *authTestContentRepo) ByID(_ context.Context, id string) (content.Content, error) {
	for _, c := range r.items {
		if c.ID == id {
			return c, nil
		}
	}
	return content.Content{}, content.ErrNotFound
}
func (r *authTestContentRepo) List(_ context.Context, p content.ListParams) (content.ListResult, error) {
	start := min((p.Page-1)*p.PerPage, len(r.items))
	end := min(start+p.PerPage, len(r.items))
	return content.ListResult{Items: r.items[start:end], Total: len(r.items)}, nil
}

type authTestFixture struct {
	router *gin.Engine
	repo   *authTestContentRepo
}

// newAuthTestFixture wires NewRouter the way cmd/api/main.go does, with the
// real identityhttp Auth() and CSRF() middleware and in-memory repositories.
func newAuthTestFixture(t *testing.T) authTestFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	hash, err := identity.HashPassword(authTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	identityRepo := &authTestIdentityRepo{
		user:     identity.UserRecord{User: identity.User{ID: "test-user", Email: authTestEmail}, PasswordHash: hash, Active: true},
		sessions: make(map[[32]byte]identity.Session),
	}
	auth := identityhttp.New(identity.NewService(identityRepo, 24*time.Hour), authTestOrigin, false)
	contentRepo := &authTestContentRepo{}
	contents := contenthttp.New(content.NewService(contentRepo), auth.Auth(), auth.CSRF())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, contents)
	return authTestFixture{router: router, repo: contentRepo}
}

// do sends a request. Empty header values are omitted.
func (f authTestFixture) do(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.RemoteAddr = "192.0.2.1:1234"
	for k, v := range headers {
		if v != "" {
			request.Header.Set(k, v)
		}
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

// login signs in through POST /api/v1/auth/login and returns the session
// cookie and CSRF token.
func (f authTestFixture) login(t *testing.T) (*http.Cookie, string) {
	t.Helper()
	response := f.do(http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+authTestEmail+`","password":"`+authTestPassword+`"}`, nil,
		map[string]string{"Origin": authTestOrigin, "Content-Type": "application/json"})
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Data struct {
			CSRF string `json:"csrf_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "golang_core_session" && cookie.Value != "" && body.Data.CSRF != "" {
			return cookie, body.Data.CSRF
		}
	}
	t.Fatal("login did not return the session cookie and csrf_token")
	return nil, ""
}

func requireAuthTestStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status=%d want=%d body=%s", response.Code, want, response.Body.String())
	}
}

func requireAuthTestError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	requireAuthTestStatus(t, response, status)
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", response.Body.String(), err)
	}
	if body.Error.Code != code {
		t.Fatalf("error.code=%q want=%q body=%s", body.Error.Code, code, response.Body.String())
	}
}

type authTestContent struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"slug"`
	Body   string `json:"body"`
	Status string `json:"status"`
}

func decodeAuthTestData(t *testing.T, response *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || len(envelope.Data) == 0 {
		t.Fatalf("response is not a data envelope: %q (%v)", response.Body.String(), err)
	}
	if err := json.Unmarshal(envelope.Data, dst); err != nil {
		t.Fatalf("invalid data %q: %v", envelope.Data, err)
	}
}

// requireNoContents lists as a logged-in user and requires zero items, and
// checks the repository directly.
func requireNoContents(t *testing.T, f authTestFixture, cookie *http.Cookie) {
	t.Helper()
	list := f.do(http.MethodGet, "/api/v1/contents", "", cookie, nil)
	requireAuthTestStatus(t, list, http.StatusOK)
	var data struct {
		Items []authTestContent `json:"items"`
	}
	decodeAuthTestData(t, list, &data)
	if len(data.Items) != 0 || len(f.repo.items) != 0 {
		t.Fatalf("content was created: list=%d repo=%d", len(data.Items), len(f.repo.items))
	}
}

func TestContentUnauthenticatedReads(t *testing.T) {
	f := newAuthTestFixture(t)
	for _, path := range []string{"/api/v1/contents", "/api/v1/contents/00000000-0000-4000-8000-000000000001"} {
		t.Run("GET "+path, func(t *testing.T) {
			requireAuthTestError(t, f.do(http.MethodGet, path, "", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
}

func TestContentUnauthenticatedCreate(t *testing.T) {
	f := newAuthTestFixture(t)
	cookie, token := f.login(t)
	t.Run("POST without session cookie", func(t *testing.T) {
		response := f.do(http.MethodPost, "/api/v1/contents", authTestBody, nil, map[string]string{
			"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json",
		})
		requireAuthTestError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
	})
	t.Run("nothing created", func(t *testing.T) { requireNoContents(t, f, cookie) })
}

func TestContentCreateCSRFRejections(t *testing.T) {
	f := newAuthTestFixture(t)
	cookie, token := f.login(t)
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"missing X-CSRF-Token", map[string]string{"Origin": authTestOrigin}},
		{"wrong X-CSRF-Token", map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": "wrong-" + token}},
		{"foreign Origin", map[string]string{"Origin": "https://evil.example.test", "X-CSRF-Token": token}},
		{"no Origin and no Referer", map[string]string{"X-CSRF-Token": token}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.headers["Content-Type"] = "application/json"
			requireAuthTestError(t, f.do(http.MethodPost, "/api/v1/contents", authTestBody, cookie, tc.headers), http.StatusForbidden, "FORBIDDEN")
		})
	}
	t.Run("nothing created", func(t *testing.T) { requireNoContents(t, f, cookie) })
}

func TestContentCreateAndReadAuthenticated(t *testing.T) {
	f := newAuthTestFixture(t)
	cookie, token := f.login(t)
	var created authTestContent
	t.Run("POST with valid CSRF and Origin", func(t *testing.T) {
		response := f.do(http.MethodPost, "/api/v1/contents", authTestBody, cookie, map[string]string{
			"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json",
		})
		requireAuthTestStatus(t, response, http.StatusCreated)
		decodeAuthTestData(t, response, &created)
		want := authTestContent{ID: created.ID, Title: "Hello", Slug: "hello", Body: "World", Status: "draft"}
		if created.ID == "" || created != want {
			t.Fatalf("created=%+v want=%+v", created, want)
		}
	})
	if created.ID == "" {
		t.Fatal("no created content to read")
	}
	t.Run("GET list contains created item", func(t *testing.T) {
		response := f.do(http.MethodGet, "/api/v1/contents", "", cookie, nil)
		requireAuthTestStatus(t, response, http.StatusOK)
		var data struct {
			Items []authTestContent `json:"items"`
		}
		decodeAuthTestData(t, response, &data)
		if len(data.Items) != 1 || data.Items[0] != created {
			t.Fatalf("items=%+v want one item %+v", data.Items, created)
		}
	})
	t.Run("GET by id returns the content", func(t *testing.T) {
		response := f.do(http.MethodGet, "/api/v1/contents/"+created.ID, "", cookie, nil)
		requireAuthTestStatus(t, response, http.StatusOK)
		var got authTestContent
		decodeAuthTestData(t, response, &got)
		if got != created {
			t.Fatalf("got=%+v want=%+v", got, created)
		}
	})
}

func requireAuthTestNoStore(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if v := response.Header().Values("Cache-Control"); len(v) != 1 || v[0] != "no-store" {
		t.Fatalf("Cache-Control=%q want [no-store] (status=%d)", v, response.Code)
	}
}

func TestContentNoStoreUnauthenticated(t *testing.T) {
	f := newAuthTestFixture(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/contents"},
		{http.MethodGet, "/api/v1/contents/00000000-0000-4000-8000-000000000001"},
		{http.MethodPost, "/api/v1/contents"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := f.do(tc.method, tc.path, authTestBody, nil, map[string]string{
				"Origin": authTestOrigin, "Content-Type": "application/json",
			})
			requireAuthTestError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
			requireAuthTestNoStore(t, response)
		})
	}
}

func TestContentNoStoreCSRFRejections(t *testing.T) {
	f := newAuthTestFixture(t)
	cookie, token := f.login(t)
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"missing X-CSRF-Token", map[string]string{"Origin": authTestOrigin, "Content-Type": "application/json"}},
		{"wrong X-CSRF-Token", map[string]string{"Origin": authTestOrigin, "Content-Type": "application/json", "X-CSRF-Token": "wrong-" + token}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := f.do(http.MethodPost, "/api/v1/contents", authTestBody, cookie, tc.headers)
			requireAuthTestError(t, response, http.StatusForbidden, "FORBIDDEN")
			requireAuthTestNoStore(t, response)
		})
	}
}
