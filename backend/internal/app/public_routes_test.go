package app

import (
	"context"
	"encoding/json"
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
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const (
	publicListPath   = "/api/v1/public/contents"
	publicDetailPath = "/api/v1/public/contents/published-one"
)

// publicRouterRepo is a handwritten content.PublicRepository with one entry.
type publicRouterRepo struct{}

func (publicRouterRepo) entry() content.Content {
	at := time.Date(2026, 11, 20, 1, 2, 3, 0, time.UTC)
	return content.Content{ID: "00000000-0000-4000-8000-000000000001", Title: "One", Slug: "published-one", Body: "b",
		Status: content.StatusPublished, PublishedAt: &at}
}

func (r publicRouterRepo) ListPublished(context.Context, int, int) (content.ListResult, error) {
	return content.ListResult{Items: []content.Content{r.entry()}, Total: 1}, nil
}

func (r publicRouterRepo) PublishedBySlug(_ context.Context, slug string) (content.Content, error) {
	if slug == "published-one" {
		return r.entry(), nil
	}
	return content.Content{}, content.ErrNotFound
}

// failingAuthorizer fails the test when consulted and counts the calls.
type failingAuthorizer struct {
	t     *testing.T
	calls int
}

func (a *failingAuthorizer) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	a.calls++
	a.t.Error("authorizer must not be consulted by the public routes")
	return false, nil
}

type publicRouterEnv struct {
	router  *gin.Engine
	authz   *failingAuthorizer
	session int // calls of the Admin Auth() middleware
}

// newPublicRouterEnv builds the real NewRouter with the real Admin handler and
// the real public handler. The Admin Auth() answers 401 and counts calls; it
// must never run for a public route.
func newPublicRouterEnv(t *testing.T) *publicRouterEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	env := &publicRouterEnv{authz: &failingAuthorizer{t: t}}
	auth := func(c *gin.Context) {
		env.session++
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
	}
	csrf := func(c *gin.Context) { c.Next() }
	admin := contenthttp.New(content.NewService(struct{ content.Repository }{}), auth, csrf, env.authz)
	public := contenthttp.NewPublic(content.NewPublicService(publicRouterRepo{}))
	env.router = NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), pingFunc(func(context.Context) error { return nil }),
		time.Second, nil, admin, public)
	return env
}

func (e *publicRouterEnv) do(method, path string, cookie string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	response := httptest.NewRecorder()
	e.router.ServeHTTP(response, request)
	return response
}

func requirePublicNoStore(t *testing.T, response *httptest.ResponseRecorder, label string) {
	t.Helper()
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("%s: Cache-Control = %q (status %d)", label, got, response.Code)
	}
}

func requireEnvelope(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string          `json:"code"`
			Details json.RawMessage `json:"details"`
		} `json:"error"`
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid error body %q", response.Body.String())
	}
	if response.Code != status || body.Error.Code != code || body.RequestID == "" {
		t.Fatalf("got %d %s", response.Code, response.Body.String())
	}
}

func TestPublicRoutesNeedNoSession(t *testing.T) {
	env := newPublicRouterEnv(t)
	cookies := map[string]string{
		"no cookie":   "",
		"bogus":       "golang_core_session=bogus",
		"valid shape": "golang_core_session=" + strings.Repeat("A", 43),
		"other":       "other=1; golang_core_session=",
	}
	var wantList, wantDetail string
	for name, cookie := range cookies {
		list := env.do(http.MethodGet, publicListPath, cookie)
		detail := env.do(http.MethodGet, publicDetailPath, cookie)
		if list.Code != http.StatusOK || detail.Code != http.StatusOK {
			t.Fatalf("%s: list %d detail %d", name, list.Code, detail.Code)
		}
		requirePublicNoStore(t, list, name+" list")
		requirePublicNoStore(t, detail, name+" detail")
		if wantList == "" {
			wantList, wantDetail = list.Body.String(), detail.Body.String()
		} else if list.Body.String() != wantList || detail.Body.String() != wantDetail {
			t.Fatalf("%s: response depends on the cookie", name)
		}
	}
	if env.session != 0 || env.authz.calls != 0 {
		t.Fatalf("Auth() ran %d times, authorizer %d times", env.session, env.authz.calls)
	}
}

func TestPublicRoutesBodies(t *testing.T) {
	env := newPublicRouterEnv(t)
	if got := env.do(http.MethodGet, publicDetailPath, "").Body.String(); got !=
		`{"data":{"id":"00000000-0000-4000-8000-000000000001","title":"One","slug":"published-one","body":"b","published_at":"2026-11-20T01:02:03Z"}}` {
		t.Fatalf("detail body: %s", got)
	}
	if got := env.do(http.MethodGet, publicListPath, "").Body.String(); got !=
		`{"data":{"items":[{"id":"00000000-0000-4000-8000-000000000001","title":"One","slug":"published-one","body":"b","published_at":"2026-11-20T01:02:03Z"}],"pagination":{"page":1,"per_page":20,"total":1,"total_pages":1}}}` {
		t.Fatalf("list body: %s", got)
	}
}

func TestPublicRoutesErrorsCarryNoStoreAndEnvelope(t *testing.T) {
	env := newPublicRouterEnv(t)
	for _, tc := range []struct {
		path   string
		status int
		code   string
	}{
		{publicListPath + "?page=x", http.StatusBadRequest, "VALIDATION_ERROR"},
		{publicListPath + "?per_page=0", http.StatusBadRequest, "VALIDATION_ERROR"},
		{publicListPath + "?per_page=101", http.StatusBadRequest, "VALIDATION_ERROR"},
		{publicListPath + "/missing", http.StatusNotFound, "NOT_FOUND"},
		{publicListPath + "/Bad_Slug", http.StatusNotFound, "NOT_FOUND"},
		{publicListPath + "/" + strings.Repeat("a", 256), http.StatusNotFound, "NOT_FOUND"},
		{publicListPath + "/a%2Fb", http.StatusNotFound, "NOT_FOUND"},
		{publicListPath + "/published-one/extra", http.StatusNotFound, "NOT_FOUND"},
	} {
		response := env.do(http.MethodGet, tc.path, "")
		requireEnvelope(t, response, tc.status, tc.code)
		requirePublicNoStore(t, response, tc.path)
	}
}

func TestPublicRoutesRejectWritesWith405(t *testing.T) {
	env := newPublicRouterEnv(t)
	for _, path := range []string{publicListPath, publicDetailPath, publicListPath + "/unknown-slug"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			for _, cookie := range []string{"", "golang_core_session=bogus"} {
				response := env.do(method, path, cookie)
				requireEnvelope(t, response, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
				requirePublicNoStore(t, response, method+" "+path)
			}
		}
	}
	if env.session != 0 || env.authz.calls != 0 {
		t.Fatalf("Auth() ran %d times, authorizer %d times", env.session, env.authz.calls)
	}
}

func TestPublicNoStoreDoesNotTouchOtherPaths(t *testing.T) {
	env := newPublicRouterEnv(t)
	for _, path := range []string{"/api/v1/health", "/api/v1/ready", "/api/v1/nothing", "/api/v1/public", "/api/v1/public/contentsx", "/api/v1/public/other"} {
		if got := env.do(http.MethodGet, path, "").Header().Get("Cache-Control"); got != "" {
			t.Fatalf("%s: Cache-Control = %q, want none", path, got)
		}
	}
}

func TestAdminContentRoutesStillRequireSession(t *testing.T) {
	env := newPublicRouterEnv(t)
	for _, path := range []string{"/api/v1/contents", "/api/v1/contents/123e4567-e89b-42d3-a456-426614174000"} {
		response := env.do(http.MethodGet, path, "")
		requireEnvelope(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
	}
	if env.session != 2 || env.authz.calls != 0 {
		t.Fatalf("Auth() ran %d times, authorizer %d times", env.session, env.authz.calls)
	}
}
