package contenthttp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const (
	testOrigin = "http://app.test"
	csrfToken  = "csrf-test-token"
	existingID = "123e4567-e89b-42d3-a456-426614174000"
)

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type memoryRepo struct {
	items    []content.Content
	lastList content.ListParams
	listed   bool
	creates  int
}

func (r *memoryRepo) Create(_ context.Context, c content.Content) (content.Content, error) {
	for _, existing := range r.items {
		if existing.Slug == c.Slug {
			return content.Content{}, content.ErrSlugExists
		}
	}
	r.creates++
	c.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.items)+1)
	// A non-UTC zone proves the adapter renders UTC.
	c.CreatedAt = time.Date(2026, 11, 14, 19, 47, 51, 0, time.FixedZone("ICT", 7*3600))
	c.UpdatedAt = c.CreatedAt
	r.items = append(r.items, c)
	return c, nil
}
func (r *memoryRepo) ByID(_ context.Context, id string) (content.Content, error) {
	for _, c := range r.items {
		if c.ID == id {
			return c, nil
		}
	}
	return content.Content{}, content.ErrNotFound
}
func (r *memoryRepo) List(_ context.Context, p content.ListParams) (content.ListResult, error) {
	r.lastList, r.listed = p, true
	var matching []content.Content
	for _, c := range r.items {
		if p.Status == "" || c.Status == p.Status {
			matching = append(matching, c)
		}
	}
	start := min((p.Page-1)*p.PerPage, len(matching))
	end := min(start+p.PerPage, len(matching))
	return content.ListResult{Items: matching[start:end], Total: len(matching)}, nil
}

// fakeAuth stands in for identityhttp Auth(): a request needs X-Test-Session.
func fakeAuth(c *gin.Context) {
	if c.GetHeader("X-Test-Session") == "" {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return
	}
	c.Next()
}

// fakeCSRF stands in for identityhttp CSRF(): token and Origin must match.
func fakeCSRF(c *gin.Context) {
	if c.GetHeader("X-CSRF-Token") != csrfToken || c.GetHeader("Origin") != testOrigin {
		httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
		return
	}
	c.Next()
}

func newRouter(repo *memoryRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(content.NewService(repo), fakeAuth, fakeCSRF).Register(router.Group("/api/v1"))
	return router
}

type reply struct {
	status int
	raw    string
	header http.Header
}

func (r reply) decode(t *testing.T, dst any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.raw), dst); err != nil {
		t.Fatalf("invalid JSON %q: %v", r.raw, err)
	}
}

func (r reply) errorBody(t *testing.T) (string, []apperror.FieldError) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string                `json:"code"`
			Details []apperror.FieldError `json:"details"`
		} `json:"error"`
		RequestID string `json:"request_id"`
	}
	r.decode(t, &body)
	if body.RequestID == "" {
		t.Fatalf("error envelope without request_id: %s", r.raw)
	}
	return body.Error.Code, body.Error.Details
}

func do(router *gin.Engine, method, target, body string, headers map[string]string) reply {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		request.Header.Set(k, v)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return reply{response.Code, response.Body.String(), response.Header()}
}

var readHeaders = map[string]string{"X-Test-Session": "ok"}
var writeHeaders = map[string]string{"X-Test-Session": "ok", "X-CSRF-Token": csrfToken, "Origin": testOrigin, "Content-Type": "application/json"}

func post(router *gin.Engine, body string) reply {
	return do(router, http.MethodPost, "/api/v1/contents", body, writeHeaders)
}

func TestRoutesRequireSession(t *testing.T) {
	repo := &memoryRepo{items: []content.Content{{ID: existingID, Slug: "a"}}}
	router := newRouter(repo)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/v1/contents", ""},
		{"GET", "/api/v1/contents/" + existingID, ""},
		{"POST", "/api/v1/contents", `{"title":"t","slug":"new"}`},
	} {
		// Without a session even a valid CSRF pair gets 401, not 403.
		got := do(router, tc.method, tc.path, tc.body, map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin})
		code, _ := got.errorBody(t)
		if got.status != 401 || code != "UNAUTHORIZED" {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, got.status, got.raw)
		}
	}
	if repo.creates != 0 || repo.listed {
		t.Fatal("unauthenticated request reached the repository")
	}
}

func TestPostRequiresCSRFAndOrigin(t *testing.T) {
	for name, drop := range map[string]func(map[string]string){
		"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
		"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
		"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
		"no origin":     func(h map[string]string) { delete(h, "Origin") },
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			headers := map[string]string{}
			for k, v := range writeHeaders {
				headers[k] = v
			}
			drop(headers)
			got := do(newRouter(repo), http.MethodPost, "/api/v1/contents", `{"title":"t","slug":"s"}`, headers)
			if code, _ := got.errorBody(t); got.status != 403 || code != "FORBIDDEN" || repo.creates != 0 {
				t.Fatalf("%d %s creates=%d", got.status, got.raw, repo.creates)
			}
		})
	}
	// GET stays CSRF-free.
	if got := do(newRouter(&memoryRepo{}), "GET", "/api/v1/contents", "", readHeaders); got.status != 200 {
		t.Fatalf("GET without CSRF: %d", got.status)
	}
}

func TestCreateSuccessIgnoresClientFields(t *testing.T) {
	repo := &memoryRepo{}
	got := post(newRouter(repo), `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z","extra":{"x":[1]},"title":"  Hello  ","slug":"hello-world"}`)
	if got.status != 201 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	d := body.Data
	if !uuidShape.MatchString(d["id"].(string)) || d["id"] == "ffffffff-ffff-4fff-8fff-ffffffffffff" {
		t.Fatalf("id: %v", d["id"])
	}
	if d["title"] != "Hello" || d["slug"] != "hello-world" || d["body"] != "" || d["status"] != "draft" {
		t.Fatalf("data: %v", d)
	}
	for _, field := range []string{"created_at", "updated_at"} {
		ts, _ := d[field].(string)
		parsed, err := time.Parse(time.RFC3339, ts)
		if err != nil || !strings.HasSuffix(ts, "Z") || parsed.Year() != 2026 {
			t.Fatalf("%s = %q (%v)", field, ts, err)
		}
	}
	if len(d) != 7 {
		t.Fatalf("unexpected fields: %v", d)
	}
}

func TestCreatePublishedWithBody(t *testing.T) {
	got := post(newRouter(&memoryRepo{}), `{"title":"t","slug":"s","body":"line1\nline2","status":"published"}`)
	var body struct{ Data content.Content }
	got.decode(t, &body)
	if got.status != 201 || body.Data.Status != "published" || body.Data.Body != "line1\nline2" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestCreateDuplicateSlug(t *testing.T) {
	router := newRouter(&memoryRepo{})
	if got := post(router, `{"title":"t","slug":"dup"}`); got.status != 201 {
		t.Fatal(got.raw)
	}
	got := post(router, `{"title":"other","slug":"dup"}`)
	if code, _ := got.errorBody(t); got.status != 409 || code != "CONFLICT" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestCreateValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"missing title":    {`{"slug":"a"}`, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"null title":       {`{"title":null,"slug":"a"}`, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"blank title":      {`{"title":" \t ","slug":"a"}`, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"256 char title":   {`{"title":"` + strings.Repeat("x", 256) + `","slug":"a"}`, []apperror.FieldError{{Field: "title", Code: "max"}}},
		"missing slug":     {`{"title":"t"}`, []apperror.FieldError{{Field: "slug", Code: "required"}}},
		"slug uppercase":   {`{"title":"t","slug":"Abc"}`, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"slug underscore":  {`{"title":"t","slug":"a_b"}`, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"slug unicode":     {`{"title":"t","slug":"café"}`, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"bad status":       {`{"title":"t","slug":"a","status":"archived"}`, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"title wrong type": {`{"title":123,"slug":"a"}`, []apperror.FieldError{{Field: "title", Code: "type"}}},
		"body wrong type":  {`{"title":"t","slug":"a","body":["x"]}`, []apperror.FieldError{{Field: "body", Code: "type"}}},
		"NUL in body":      {`{"title":"t","slug":"a","body":"\u0000"}`, []apperror.FieldError{{Field: "body", Code: "format"}}},
		"empty object":     {`{}`, []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "slug", Code: "required"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			got := post(newRouter(repo), tc.body)
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, tc.fields) || repo.creates != 0 {
				t.Fatalf("%d %s", got.status, got.raw)
			}
		})
	}
	for name, body := range map[string]string{"empty body": "", "malformed": `{"title":`, "null": "null", "array": `[]`, "two values": `{"title":"t","slug":"a"}{}`} {
		got := post(newRouter(&memoryRepo{}), body)
		if code, _ := got.errorBody(t); got.status != 400 || code != "VALIDATION_ERROR" {
			t.Fatalf("%s: %d %s", name, got.status, got.raw)
		}
	}
}

func TestCreateBodyLimit(t *testing.T) {
	const limit = 1 << 20
	prefix, suffix := `{"title":"t","slug":"big","body":"`, `"}`
	repo := &memoryRepo{}
	exact := prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)) + suffix
	if len(exact) != limit {
		t.Fatalf("test body is %d bytes", len(exact))
	}
	if got := post(newRouter(repo), exact); got.status != 201 {
		t.Fatalf("body of exactly 1 MiB: %d %.200s", got.status, got.raw)
	}
	repo = &memoryRepo{}
	got := post(newRouter(repo), exact[:len(exact)-2]+"x"+suffix)
	if code, _ := got.errorBody(t); got.status != 400 || code != "VALIDATION_ERROR" || repo.creates != 0 {
		t.Fatalf("body over 1 MiB: %d %.200s", got.status, got.raw)
	}
}

func TestGet(t *testing.T) {
	repo := &memoryRepo{items: []content.Content{{
		ID: existingID, Title: "Title", Slug: "title", Body: "b", Status: content.StatusPublished,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}}}
	router := newRouter(repo)
	got := do(router, "GET", "/api/v1/contents/"+existingID, "", readHeaders)
	want := `{"data":{"id":"` + existingID + `","title":"Title","slug":"title","body":"b","status":"published","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T03:04:05Z"}}`
	if got.status != 200 || got.raw != want {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got = do(router, "GET", "/api/v1/contents/00000000-0000-4000-8000-000000000000", "", readHeaders)
	if code, _ := got.errorBody(t); got.status != 404 || code != "NOT_FOUND" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	for _, id := range []string{"abc", "123", existingID + "0", "not-a-uuid", "title;DROP%20TABLE%20contents"} {
		got = do(router, "GET", "/api/v1/contents/"+id, "", readHeaders)
		code, details := got.errorBody(t)
		if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, []apperror.FieldError{{Field: "id", Code: "uuid"}}) {
			t.Fatalf("%s: %d %s", id, got.status, got.raw)
		}
	}
}

func seeded(n int) *memoryRepo {
	repo := &memoryRepo{}
	for i := 1; i <= n; i++ {
		status := content.StatusDraft
		if i%2 == 0 {
			status = content.StatusPublished
		}
		repo.items = append(repo.items, content.Content{
			ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i), Title: fmt.Sprintf("t%d", i), Slug: fmt.Sprintf("s%d", i),
			Status: status, CreatedAt: time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC),
		})
	}
	return repo
}

type listBody struct {
	Data struct {
		Items      []map[string]any `json:"items"`
		Pagination map[string]int   `json:"pagination"`
	} `json:"data"`
}

func TestListDefaultsAndEnvelope(t *testing.T) {
	repo := seeded(45)
	got := do(newRouter(repo), "GET", "/api/v1/contents", "", readHeaders)
	var body listBody
	got.decode(t, &body)
	if got.status != 200 || len(body.Data.Items) != 20 || len(body.Data.Items[0]) != 7 {
		t.Fatalf("%d %.300s", got.status, got.raw)
	}
	if want := map[string]int{"page": 1, "per_page": 20, "total": 45, "total_pages": 3}; !reflect.DeepEqual(body.Data.Pagination, want) {
		t.Fatalf("pagination %v", body.Data.Pagination)
	}
	if want := (content.ListParams{Page: 1, PerPage: 20, Sort: "created_at", Order: "desc"}); repo.lastList != want {
		t.Fatalf("defaults: %+v", repo.lastList)
	}
}

func TestListEmptyAndBeyondLastPage(t *testing.T) {
	empty := do(newRouter(&memoryRepo{}), "GET", "/api/v1/contents", "", readHeaders)
	if want := `{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}`; empty.status != 200 || empty.raw != want {
		t.Fatalf("empty: %d %s", empty.status, empty.raw)
	}
	beyond := do(newRouter(seeded(5)), "GET", "/api/v1/contents?page=4&per_page=2", "", readHeaders)
	if want := `{"data":{"items":[],"pagination":{"page":4,"per_page":2,"total":5,"total_pages":3}}}`; beyond.status != 200 || beyond.raw != want {
		t.Fatalf("beyond: %d %s", beyond.status, beyond.raw)
	}
}

func TestListParamsForwarded(t *testing.T) {
	repo := seeded(10)
	got := do(newRouter(repo), "GET", "/api/v1/contents?page=2&per_page=3&status=published&sort=title&order=asc&unknown=1&x[]=2", "", readHeaders)
	var body listBody
	got.decode(t, &body)
	if want := (content.ListParams{Page: 2, PerPage: 3, Sort: "title", Order: "asc", Status: "published"}); repo.lastList != want {
		t.Fatalf("params: %+v", repo.lastList)
	}
	if got.status != 200 || len(body.Data.Items) == 0 || body.Data.Pagination["total"] != 5 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	for _, item := range body.Data.Items {
		if item["status"] != "published" {
			t.Fatalf("filter ignored: %v", item)
		}
	}
	for _, sort := range []string{"created_at", "updated_at", "title"} {
		for _, order := range []string{"asc", "desc"} {
			if got := do(newRouter(seeded(1)), "GET", "/api/v1/contents?sort="+sort+"&order="+order, "", readHeaders); got.status != 200 {
				t.Fatalf("%s %s: %d", sort, order, got.status)
			}
		}
	}
	if got := do(newRouter(seeded(1)), "GET", "/api/v1/contents?per_page=100&page=1", "", readHeaders); got.status != 200 {
		t.Fatalf("per_page=100: %d", got.status)
	}
}

func TestListValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		query  string
		fields []apperror.FieldError
	}{
		"page zero":          {"page=0", []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page negative":      {"page=-3", []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page text":          {"page=abc", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page empty":         {"page=", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page float":         {"page=1.5", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page overflow":      {"page=99999999999999999999", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page above max":     {"page=10000001", []apperror.FieldError{{Field: "page", Code: "max"}}},
		"per_page zero":      {"per_page=0", []apperror.FieldError{{Field: "per_page", Code: "min"}}},
		"per_page 101":       {"per_page=101", []apperror.FieldError{{Field: "per_page", Code: "max"}}},
		"per_page text":      {"per_page=many", []apperror.FieldError{{Field: "per_page", Code: "type"}}},
		"both ints text":     {"page=a&per_page=b", []apperror.FieldError{{Field: "page", Code: "type"}, {Field: "per_page", Code: "type"}}},
		"sort unknown":       {"sort=slug", []apperror.FieldError{{Field: "sort", Code: "oneof"}}},
		"sort empty":         {"sort=", []apperror.FieldError{{Field: "sort", Code: "oneof"}}},
		"sort injection":     {"sort=" + url.QueryEscape("title;DROP TABLE contents"), []apperror.FieldError{{Field: "sort", Code: "oneof"}}},
		"sort injection 2":   {"sort=" + url.QueryEscape("title DESC; DELETE FROM contents --"), []apperror.FieldError{{Field: "sort", Code: "oneof"}}},
		"order unknown":      {"order=up", []apperror.FieldError{{Field: "order", Code: "oneof"}}},
		"order empty":        {"order=", []apperror.FieldError{{Field: "order", Code: "oneof"}}},
		"order injection":    {"order=" + url.QueryEscape("asc;DROP TABLE contents"), []apperror.FieldError{{Field: "order", Code: "oneof"}}},
		"status unknown":     {"status=archived", []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"status empty":       {"status=", []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"status injection":   {"status=" + url.QueryEscape("draft' OR '1'='1"), []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"status wrong case":  {"status=Draft", []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"several wrong":      {"sort=x&order=y&status=z", []apperror.FieldError{{Field: "sort", Code: "oneof"}, {Field: "order", Code: "oneof"}, {Field: "status", Code: "oneof"}}},
		"int and empty stat": {"page=x&status=", []apperror.FieldError{{Field: "page", Code: "type"}, {Field: "status", Code: "oneof"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := seeded(3)
			got := do(newRouter(repo), "GET", "/api/v1/contents?"+tc.query, "", readHeaders)
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, tc.fields) {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			if repo.listed {
				t.Fatal("invalid query reached the repository")
			}
		})
	}
}

func requireNoStore(t *testing.T, name string, got reply, status int) {
	t.Helper()
	if got.status != status {
		t.Fatalf("%s: status=%d want=%d body=%s", name, got.status, status, got.raw)
	}
	if v := got.header.Values("Cache-Control"); len(v) != 1 || v[0] != "no-store" {
		t.Fatalf("%s: Cache-Control=%q want [no-store]", name, v)
	}
}

func TestCacheControlNoStoreOnSuccess(t *testing.T) {
	router := newRouter(seeded(1))
	requireNoStore(t, "list 200", do(router, "GET", "/api/v1/contents", "", readHeaders), http.StatusOK)
	requireNoStore(t, "get 200", do(router, "GET", "/api/v1/contents/00000000-0000-4000-8000-000000000001", "", readHeaders), http.StatusOK)
	requireNoStore(t, "post 201", post(router, `{"title":"t","slug":"new-slug"}`), http.StatusCreated)
}

func TestCacheControlNoStoreOnErrors(t *testing.T) {
	router := newRouter(seeded(1))
	requireNoStore(t, "bad query 400", do(router, "GET", "/api/v1/contents?page=abc", "", readHeaders), http.StatusBadRequest)
	requireNoStore(t, "bad id 400", do(router, "GET", "/api/v1/contents/not-a-uuid", "", readHeaders), http.StatusBadRequest)
	requireNoStore(t, "bad body 400", post(router, `{"title":`), http.StatusBadRequest)
	requireNoStore(t, "unknown id 404", do(router, "GET", "/api/v1/contents/00000000-0000-4000-8000-000000000000", "", readHeaders), http.StatusNotFound)
	requireNoStore(t, "first slug 201", post(router, `{"title":"t","slug":"dup"}`), http.StatusCreated)
	requireNoStore(t, "duplicate slug 409", post(router, `{"title":"other","slug":"dup"}`), http.StatusConflict)
}

func TestCacheControlNoStoreOnAuthRejections(t *testing.T) {
	router := newRouter(&memoryRepo{})
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/contents"},
		{"GET", "/api/v1/contents/" + existingID},
		{"POST", "/api/v1/contents"},
	} {
		requireNoStore(t, "401 "+tc.method+" "+tc.path, do(router, tc.method, tc.path, "", nil), http.StatusUnauthorized)
	}
	missing := map[string]string{"X-Test-Session": "ok", "Origin": testOrigin}
	requireNoStore(t, "403 missing csrf", do(router, "POST", "/api/v1/contents", `{"title":"t","slug":"s"}`, missing), http.StatusForbidden)
	wrong := map[string]string{"X-Test-Session": "ok", "Origin": testOrigin, "X-CSRF-Token": "other"}
	requireNoStore(t, "403 wrong csrf", do(router, "POST", "/api/v1/contents", `{"title":"t","slug":"s"}`, wrong), http.StatusForbidden)
}
