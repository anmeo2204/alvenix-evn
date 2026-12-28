package contenthttp

import (
	"context"
	"encoding/json"
	"errors"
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
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const (
	testOrigin = "http://app.test"
	csrfToken  = "csrf-test-token"
	existingID = "123e4567-e89b-42d3-a456-426614174000"
	testUserID = "11111111-1111-4111-8111-111111111111"
)

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type memoryRepo struct {
	items      []content.Content
	deleted    map[string]bool // soft-deleted IDs; their slugs stay reserved
	referenced map[string]bool // soft-deleted IDs media still references
	lastList   content.ListParams
	listed     bool
	creates    int
	updates    int
	deletes    int

	transitions   int         // lifecycle repository calls
	transitionErr error       // returned by every lifecycle call when set
	scheduledWith []time.Time // times the repository received in Schedule
}

var updatedAt = time.Date(2026, 11, 20, 8, 0, 0, 0, time.FixedZone("ICT", 7*3600))

func (r *memoryRepo) live(id string) int {
	for i, c := range r.items {
		if c.ID == id && !r.deleted[id] {
			return i
		}
	}
	return -1
}

func (r *memoryRepo) Update(_ context.Context, id string, p content.UpdateParams) (content.Content, error) {
	r.updates++
	i := r.live(id)
	if i < 0 {
		return content.Content{}, content.ErrNotFound
	}
	if p.Slug != nil {
		for j, other := range r.items {
			if j != i && other.Slug == *p.Slug {
				return content.Content{}, content.ErrSlugExists
			}
		}
	}
	c := r.items[i]
	if p.Title != nil {
		c.Title = *p.Title
	}
	if p.Slug != nil {
		c.Slug = *p.Slug
	}
	if p.Body != nil {
		c.Body = *p.Body
	}
	if p.Status != nil {
		c.Status = content.Status(*p.Status)
	}
	c.UpdatedAt = updatedAt
	r.items[i] = c
	return c, nil
}

func (r *memoryRepo) Delete(_ context.Context, id string) error {
	r.deletes++
	if r.live(id) < 0 {
		return content.ErrNotFound
	}
	if r.deleted == nil {
		r.deleted = map[string]bool{}
	}
	r.deleted[id] = true
	return nil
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
	if i := r.live(id); i >= 0 {
		return r.items[i], nil
	}
	return content.Content{}, content.ErrNotFound
}
func (r *memoryRepo) List(_ context.Context, p content.ListParams) (content.ListResult, error) {
	r.lastList, r.listed = p, true
	var matching []content.Content
	for _, c := range r.items {
		if !r.deleted[c.ID] && (p.Status == "" || c.Status == p.Status) {
			matching = append(matching, c)
		}
	}
	start := min((p.Page-1)*p.PerPage, len(matching))
	end := min(start+p.PerPage, len(matching))
	return content.ListResult{Items: matching[start:end], Total: len(matching)}, nil
}

// fakeAuth stands in for identityhttp Auth(): a request needs X-Test-Session,
// and then carries the principal testUserID like the real middleware sets it.
func fakeAuth(c *gin.Context) {
	if c.GetHeader("X-Test-Session") == "" {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return
	}
	c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(),
		identity.Principal{User: identity.User{ID: testUserID}}))
	c.Next()
}

// fakeAuthz is an rbachttp.Authorizer that holds exactly the listed permissions
// and records every question it is asked.
type fakeAuthz struct {
	granted map[rbac.Permission]bool
	err     error
	asked   []rbac.Permission
	users   []string
}

func grant(perms ...rbac.Permission) *fakeAuthz {
	a := &fakeAuthz{granted: map[rbac.Permission]bool{}}
	for _, p := range perms {
		a.granted[p] = true
	}
	return a
}

// grantAllContent is the explicit fixture of the router helper newRouter.
func grantAllContent() *fakeAuthz {
	return grant(rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete, rbac.ContentRestore, rbac.ContentPurge, rbac.ContentPublish)
}

func (a *fakeAuthz) HasPermission(_ context.Context, userID string, p rbac.Permission) (bool, error) {
	a.asked, a.users = append(a.asked, p), append(a.users, userID)
	return a.granted[p], a.err
}

// fakeCSRF stands in for identityhttp CSRF(): token and Origin must match.
func fakeCSRF(c *gin.Context) {
	if c.GetHeader("X-CSRF-Token") != csrfToken || c.GetHeader("Origin") != testOrigin {
		httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
		return
	}
	c.Next()
}

// newRouter holds all four content permissions, so the tests that use it
// exercise Content behavior and not authorization.
func newRouter(repo *memoryRepo) *gin.Engine { return newRouterWith(repo, grantAllContent()) }

func newRouterWith(repo *memoryRepo, authz rbachttp.Authorizer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(content.NewService(repo), fakeAuth, fakeCSRF, authz).Register(router.Group("/api/v1"))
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
		{"PATCH", "/api/v1/contents/" + existingID, `{"title":"t"}`},
		{"DELETE", "/api/v1/contents/" + existingID, ""},
	} {
		// Without a session even a valid CSRF pair gets 401, not 403.
		got := do(router, tc.method, tc.path, tc.body, map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin})
		code, _ := got.errorBody(t)
		if got.status != 401 || code != "UNAUTHORIZED" {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, got.status, got.raw)
		}
	}
	if repo.creates != 0 || repo.updates != 0 || repo.deletes != 0 || repo.listed {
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
	if len(d) != 9 || d["scheduled_at"] != nil || d["published_at"] != nil {
		t.Fatalf("unexpected fields: %v", d)
	}
}

func TestCreateDraftWithBody(t *testing.T) {
	got := post(newRouter(&memoryRepo{}), `{"title":"t","slug":"s","body":"line1\nline2","status":"draft"}`)
	var body struct{ Data content.Content }
	got.decode(t, &body)
	if got.status != 201 || body.Data.Status != "draft" || body.Data.Body != "line1\nline2" {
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
	want := `{"data":{"id":"` + existingID + `","title":"Title","slug":"title","body":"b","status":"published","scheduled_at":null,"published_at":null,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T03:04:05Z"}}`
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
	if got.status != 200 || len(body.Data.Items) != 20 || len(body.Data.Items[0]) != 9 {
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
		"status unknown":     {"status=deleted", []apperror.FieldError{{Field: "status", Code: "oneof"}}},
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
		{"PATCH", "/api/v1/contents/" + existingID},
		{"DELETE", "/api/v1/contents/" + existingID},
	} {
		requireNoStore(t, "401 "+tc.method+" "+tc.path, do(router, tc.method, tc.path, "", nil), http.StatusUnauthorized)
	}
	missing := map[string]string{"X-Test-Session": "ok", "Origin": testOrigin}
	requireNoStore(t, "403 missing csrf", do(router, "POST", "/api/v1/contents", `{"title":"t","slug":"s"}`, missing), http.StatusForbidden)
	wrong := map[string]string{"X-Test-Session": "ok", "Origin": testOrigin, "X-CSRF-Token": "other"}
	requireNoStore(t, "403 wrong csrf", do(router, "POST", "/api/v1/contents", `{"title":"t","slug":"s"}`, wrong), http.StatusForbidden)
}

func patch(router *gin.Engine, id, body string) reply {
	return do(router, http.MethodPatch, "/api/v1/contents/"+id, body, writeHeaders)
}

func remove(router *gin.Engine, id string) reply {
	return do(router, http.MethodDelete, "/api/v1/contents/"+id, "", writeHeaders)
}

const (
	oldCreated = "2026-01-02T03:04:05Z"
	oldUpdated = "2026-01-03T03:04:05Z"
)

// withEntry returns a repository holding one live entry with id existingID.
func withEntry() *memoryRepo {
	return &memoryRepo{items: []content.Content{{
		ID: existingID, Title: "Old title", Slug: "old-slug", Body: "old body", Status: content.StatusDraft,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}}}
}

func TestPatchPartialUpdateKeepsAbsentFields(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"title":         {`{"title":"  New title  "}`, `{"data":{"id":"` + existingID + `","title":"New title","slug":"old-slug","body":"old body","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"slug":          {`{"slug":"new-slug"}`, `{"data":{"id":"` + existingID + `","title":"Old title","slug":"new-slug","body":"old body","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"empty body":    {`{"body":""}`, `{"data":{"id":"` + existingID + `","title":"Old title","slug":"old-slug","body":"","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"status":        {`{"status":"draft"}`, `{"data":{"id":"` + existingID + `","title":"Old title","slug":"old-slug","body":"old body","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"own slug":      {`{"slug":"old-slug"}`, `{"data":{"id":"` + existingID + `","title":"Old title","slug":"old-slug","body":"old body","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"all fields":    {`{"title":"T","slug":"s","body":"b","status":"draft"}`, `{"data":{"id":"` + existingID + `","title":"T","slug":"s","body":"b","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
		"upper-case id": {`{"title":"T2"}`, `{"data":{"id":"` + existingID + `","title":"T2","slug":"old-slug","body":"old body","status":"draft","scheduled_at":null,"published_at":null,"created_at":"` + oldCreated + `","updated_at":"2026-11-20T01:00:00Z"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			id := existingID
			if name == "upper-case id" {
				id = strings.ToUpper(existingID)
			}
			got := patch(newRouter(withEntry()), id, tc.body)
			requireNoStore(t, name, got, http.StatusOK)
			if got.raw != tc.want {
				t.Fatalf("got  %s\nwant %s", got.raw, tc.want)
			}
			if strings.Contains(got.raw, "deleted_at") {
				t.Fatal("response exposes deleted_at")
			}
		})
	}
}

func TestPatchPersistsAndIsVisibleToGet(t *testing.T) {
	router := newRouter(withEntry())
	if got := patch(router, existingID, `{"title":"Changed","body":""}`); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got := do(router, "GET", "/api/v1/contents/"+existingID, "", readHeaders)
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	if body.Data["title"] != "Changed" || body.Data["body"] != "" || body.Data["slug"] != "old-slug" || body.Data["created_at"] != oldCreated || body.Data["updated_at"] == oldUpdated {
		t.Fatalf("%v", body.Data)
	}
}

func TestPatchIgnoresClientControlledFields(t *testing.T) {
	repo := withEntry()
	got := patch(newRouter(repo), existingID, `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z","deleted_at":"2001-01-01T00:00:00Z","extra":{"x":[1]},"title":"Kept"}`)
	if got.status != 200 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	c := repo.items[0]
	if c.ID != existingID || c.Title != "Kept" || c.CreatedAt.Year() != 2026 || c.UpdatedAt != updatedAt || repo.deleted[existingID] {
		t.Fatalf("client fields leaked into the entry: %+v deleted=%v", c, repo.deleted)
	}
	// Still visible: deleted_at in the payload must not delete the entry.
	if got := do(newRouter(repo), "GET", "/api/v1/contents/"+existingID, "", readHeaders); got.status != 200 {
		t.Fatalf("entry disappeared: %d", got.status)
	}
}

func TestPatchRejectsNull(t *testing.T) {
	for _, field := range []string{"title", "slug", "body", "status"} {
		t.Run(field, func(t *testing.T) {
			repo := withEntry()
			got := patch(newRouter(repo), existingID, `{"`+field+`":null}`)
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, []apperror.FieldError{{Field: field, Code: "required"}}) || repo.updates != 0 {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			requireNoStore(t, field, got, http.StatusBadRequest)
		})
	}
	// A null next to a valid field still rejects the whole request.
	repo := withEntry()
	got := patch(newRouter(repo), existingID, `{"title":"fine","slug":null,"status":null}`)
	_, details := got.errorBody(t)
	if got.status != 400 || !reflect.DeepEqual(details, []apperror.FieldError{{Field: "slug", Code: "required"}, {Field: "status", Code: "required"}}) || repo.updates != 0 || repo.items[0].Title != "Old title" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestPatchRequiresUpdatableField(t *testing.T) {
	for name, body := range map[string]string{
		"empty object":    `{}`,
		"only id":         `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff"}`,
		"only timestamps": `{"created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z"}`,
		"only deleted_at": `{"deleted_at":"2001-01-01T00:00:00Z"}`,
		"only unknown":    `{"extra":{"x":[1]},"foo":"bar"}`,
	} {
		t.Run(name, func(t *testing.T) {
			repo := withEntry()
			got := patch(newRouter(repo), existingID, body)
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || len(details) != 0 || repo.updates != 0 {
				t.Fatalf("%d %s", got.status, got.raw)
			}
		})
	}
}

func TestPatchValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"empty title":       {`{"title":""}`, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"blank title":       {`{"title":" \t "}`, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"256 char title":    {`{"title":"` + strings.Repeat("x", 256) + `"}`, []apperror.FieldError{{Field: "title", Code: "max"}}},
		"NUL in title":      {`{"title":"a\u0000b"}`, []apperror.FieldError{{Field: "title", Code: "format"}}},
		"empty slug":        {`{"slug":""}`, []apperror.FieldError{{Field: "slug", Code: "required"}}},
		"slug uppercase":    {`{"slug":"Abc"}`, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"slug underscore":   {`{"slug":"a_b"}`, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"slug too long":     {`{"slug":"` + strings.Repeat("a", 256) + `"}`, []apperror.FieldError{{Field: "slug", Code: "max"}}},
		"NUL in body":       {`{"body":"\u0000"}`, []apperror.FieldError{{Field: "body", Code: "format"}}},
		"bad status":        {`{"status":"archived"}`, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"empty status":      {`{"status":""}`, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"title wrong type":  {`{"title":123}`, []apperror.FieldError{{Field: "title", Code: "type"}}},
		"slug wrong type":   {`{"slug":true}`, []apperror.FieldError{{Field: "slug", Code: "type"}}},
		"body wrong type":   {`{"body":["x"]}`, []apperror.FieldError{{Field: "body", Code: "type"}}},
		"status wrong type": {`{"status":{"a":1}}`, []apperror.FieldError{{Field: "status", Code: "type"}}},
		"several":           {`{"title":"","slug":"A","status":"x"}`, []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "slug", Code: "format"}, {Field: "status", Code: "oneof"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := withEntry()
			got := patch(newRouter(repo), existingID, tc.body)
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, tc.fields) || repo.updates != 0 {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			if strings.Contains(got.raw, "Old title") {
				t.Fatal("error echoes stored data")
			}
		})
	}
	for name, body := range map[string]string{"empty body": "", "malformed": `{"title":`, "null": "null", "array": `[]`, "two values": `{"title":"t"}{}`} {
		repo := withEntry()
		got := patch(newRouter(repo), existingID, body)
		if code, _ := got.errorBody(t); got.status != 400 || code != "VALIDATION_ERROR" || repo.updates != 0 {
			t.Fatalf("%s: %d %s", name, got.status, got.raw)
		}
	}
}

func TestPatchInvalidID(t *testing.T) {
	for _, id := range []string{"abc", "123", existingID + "0", "not-a-uuid", "title;DROP%20TABLE%20contents"} {
		repo := withEntry()
		for name, got := range map[string]reply{"patch": patch(newRouter(repo), id, `{"title":"x"}`), "delete": remove(newRouter(repo), id)} {
			code, details := got.errorBody(t)
			if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, []apperror.FieldError{{Field: "id", Code: "uuid"}}) {
				t.Fatalf("%s %s: %d %s", name, id, got.status, got.raw)
			}
		}
		if repo.updates != 0 || repo.deletes != 0 {
			t.Fatalf("invalid id %q reached the repository", id)
		}
	}
}

func TestPatchNotFound(t *testing.T) {
	router := newRouter(withEntry())
	got := patch(router, "00000000-0000-4000-8000-000000000000", `{"title":"x"}`)
	if code, _ := got.errorBody(t); got.status != 404 || code != "NOT_FOUND" {
		t.Fatalf("missing: %d %s", got.status, got.raw)
	}
	if got := remove(router, existingID); got.status != 204 {
		t.Fatalf("delete: %d %s", got.status, got.raw)
	}
	got = patch(router, existingID, `{"title":"x"}`)
	if code, _ := got.errorBody(t); got.status != 404 || code != "NOT_FOUND" {
		t.Fatalf("soft-deleted: %d %s", got.status, got.raw)
	}
}

func TestPatchDuplicateSlug(t *testing.T) {
	repo := withEntry()
	repo.items = append(repo.items, content.Content{ID: "00000000-0000-4000-8000-000000000002", Title: "Other", Slug: "taken", Status: content.StatusDraft})
	router := newRouter(repo)
	got := patch(router, existingID, `{"slug":"taken"}`)
	if code, _ := got.errorBody(t); got.status != 409 || code != "CONFLICT" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	if repo.items[0].Slug != "old-slug" {
		t.Fatal("conflicting PATCH changed the row")
	}
	// The slug of the same row is not a conflict.
	if got := patch(router, existingID, `{"slug":"old-slug"}`); got.status != 200 {
		t.Fatalf("own slug: %d %s", got.status, got.raw)
	}
}

func TestPatchBodyLimit(t *testing.T) {
	const limit = 1 << 20
	prefix, suffix := `{"body":"`, `"}`
	exact := prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)) + suffix
	if len(exact) != limit {
		t.Fatalf("test body is %d bytes", len(exact))
	}
	repo := withEntry()
	if got := patch(newRouter(repo), existingID, exact); got.status != 200 {
		t.Fatalf("body of exactly 1 MiB: %d %.200s", got.status, got.raw)
	}
	repo = withEntry()
	got := patch(newRouter(repo), existingID, exact[:len(exact)-2]+"x"+suffix)
	if code, _ := got.errorBody(t); got.status != 400 || code != "VALIDATION_ERROR" || repo.updates != 0 {
		t.Fatalf("body over 1 MiB: %d %.200s", got.status, got.raw)
	}
}

func TestDeleteReturnsNoContent(t *testing.T) {
	repo := withEntry()
	router := newRouter(repo)
	got := remove(router, existingID)
	requireNoStore(t, "delete 204", got, http.StatusNoContent)
	if got.raw != "" {
		t.Fatalf("204 with body %q", got.raw)
	}
	// Soft delete keeps the row; only the repository flag changes.
	if len(repo.items) != 1 || !repo.deleted[existingID] {
		t.Fatalf("items=%d deleted=%v", len(repo.items), repo.deleted)
	}
	if repo.items[0].UpdatedAt.Year() != 2026 || repo.items[0].UpdatedAt != time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC) {
		t.Fatalf("delete touched updated_at: %v", repo.items[0].UpdatedAt)
	}
}

func TestDeleteTwiceIsNotFound(t *testing.T) {
	router := newRouter(withEntry())
	if got := remove(router, existingID); got.status != 204 {
		t.Fatalf("first: %d %s", got.status, got.raw)
	}
	got := remove(router, existingID)
	requireNoStore(t, "second delete", got, http.StatusNotFound)
	if code, _ := got.errorBody(t); code != "NOT_FOUND" {
		t.Fatalf("%s", got.raw)
	}
	got = remove(router, "00000000-0000-4000-8000-000000000000")
	if code, _ := got.errorBody(t); got.status != 404 || code != "NOT_FOUND" {
		t.Fatalf("missing: %d %s", got.status, got.raw)
	}
}

func TestSoftDeletedIsHiddenFromGetAndList(t *testing.T) {
	repo := seeded(5) // ids ...0001 to ...0005, odd ones draft, even published
	router := newRouter(repo)
	deletedID := "00000000-0000-4000-8000-000000000002" // published
	if got := remove(router, deletedID); got.status != 204 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got := do(router, "GET", "/api/v1/contents/"+deletedID, "", readHeaders)
	if code, _ := got.errorBody(t); got.status != 404 || code != "NOT_FOUND" {
		t.Fatalf("get deleted: %d %s", got.status, got.raw)
	}
	for name, tc := range map[string]struct {
		query      string
		items      int
		total      int
		totalPages int
	}{
		"all":            {"", 4, 4, 1},
		"per_page 2":     {"?per_page=2", 2, 4, 2},
		"per_page 3":     {"?per_page=3&page=2", 1, 4, 2},
		"published only": {"?status=published", 1, 1, 1},
		"draft only":     {"?status=draft", 3, 3, 1},
	} {
		t.Run(name, func(t *testing.T) {
			got := do(router, "GET", "/api/v1/contents"+tc.query, "", readHeaders)
			var body listBody
			got.decode(t, &body)
			if got.status != 200 || len(body.Data.Items) != tc.items || body.Data.Pagination["total"] != tc.total || body.Data.Pagination["total_pages"] != tc.totalPages {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			for _, item := range body.Data.Items {
				if item["id"] == deletedID {
					t.Fatal("deleted entry listed")
				}
			}
		})
	}
}

func TestCreateWithSoftDeletedSlugConflicts(t *testing.T) {
	router := newRouter(seeded(1))
	if got := remove(router, "00000000-0000-4000-8000-000000000001"); got.status != 204 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got := post(router, `{"title":"again","slug":"s1"}`)
	if code, _ := got.errorBody(t); got.status != 409 || code != "CONFLICT" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestPatchAndDeleteRequireCSRFAndOrigin(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		for name, drop := range map[string]func(map[string]string){
			"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
			"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
			"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
			"no origin":     func(h map[string]string) { delete(h, "Origin") },
		} {
			t.Run(method+" "+name, func(t *testing.T) {
				repo := withEntry()
				headers := map[string]string{}
				for k, v := range writeHeaders {
					headers[k] = v
				}
				drop(headers)
				got := do(newRouter(repo), method, "/api/v1/contents/"+existingID, `{"title":"x"}`, headers)
				requireNoStore(t, name, got, http.StatusForbidden)
				if code, _ := got.errorBody(t); code != "FORBIDDEN" || repo.updates != 0 || repo.deletes != 0 || repo.deleted[existingID] {
					t.Fatalf("%s: %s updates=%d deletes=%d", name, got.raw, repo.updates, repo.deletes)
				}
			})
		}
	}
}

func TestCacheControlNoStoreOnPatchAndDelete(t *testing.T) {
	repo := withEntry()
	repo.items = append(repo.items, content.Content{ID: "00000000-0000-4000-8000-000000000002", Title: "Other", Slug: "taken"})
	router := newRouter(repo)
	requireNoStore(t, "patch 200", patch(router, existingID, `{"title":"x"}`), http.StatusOK)
	requireNoStore(t, "patch 400 body", patch(router, existingID, `{}`), http.StatusBadRequest)
	requireNoStore(t, "patch 400 id", patch(router, "nope", `{"title":"x"}`), http.StatusBadRequest)
	requireNoStore(t, "patch 404", patch(router, "00000000-0000-4000-8000-000000000000", `{"title":"x"}`), http.StatusNotFound)
	requireNoStore(t, "patch 409", patch(router, existingID, `{"slug":"taken"}`), http.StatusConflict)
	requireNoStore(t, "delete 204", remove(router, existingID), http.StatusNoContent)
	requireNoStore(t, "delete 404", remove(router, existingID), http.StatusNotFound)
	requireNoStore(t, "delete 400", remove(router, "nope"), http.StatusBadRequest)
}

// routeCases lists the five routes with the permission each one requires.
func routeCases() []struct {
	method, path, body string
	perm               rbac.Permission
	headers            map[string]string
} {
	return []struct {
		method, path, body string
		perm               rbac.Permission
		headers            map[string]string
	}{
		{"GET", "/api/v1/contents", "", rbac.ContentList, readHeaders},
		{"GET", "/api/v1/contents/" + existingID, "", rbac.ContentRead, readHeaders},
		{"POST", "/api/v1/contents", `{"title":"t","slug":"new"}`, rbac.ContentCreate, writeHeaders},
		{"PATCH", "/api/v1/contents/" + existingID, `{"title":"changed"}`, rbac.ContentUpdate, writeHeaders},
		{"DELETE", "/api/v1/contents/" + existingID, "", rbac.ContentDelete, writeHeaders},
	}
}

func TestEachRouteAsksForItsOwnPermission(t *testing.T) {
	for _, tc := range routeCases() {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			// Holding every content permission except the required one is 403.
			all := []rbac.Permission{rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete}
			var others []rbac.Permission
			for _, p := range all {
				if p != tc.perm {
					others = append(others, p)
				}
			}
			repo := withEntry()
			denied := grant(others...)
			got := do(newRouterWith(repo, denied), tc.method, tc.path, tc.body, tc.headers)
			code, _ := got.errorBody(t)
			if got.status != 403 || code != "FORBIDDEN" {
				t.Fatalf("without %s: %d %s", tc.perm, got.status, got.raw)
			}
			if repo.creates != 0 || repo.updates != 0 || repo.deletes != 0 || repo.listed {
				t.Fatal("denied request reached the repository")
			}
			if len(denied.asked) != 1 || denied.asked[0] != tc.perm || denied.users[0] != testUserID {
				t.Fatalf("asked %v for %v, want one question %s for %s", denied.asked, denied.users, tc.perm, testUserID)
			}
			// Holding only the required permission is allowed.
			allowed := grant(tc.perm)
			got = do(newRouterWith(withEntry(), allowed), tc.method, tc.path, tc.body, tc.headers)
			if got.status < 200 || got.status > 299 {
				t.Fatalf("with only %s: %d %s", tc.perm, got.status, got.raw)
			}
		})
	}
}

func TestPermissionDeniedKeepsEnvelopeAndNoStore(t *testing.T) {
	router := newRouterWith(withEntry(), grant())
	for _, tc := range routeCases() {
		got := do(router, tc.method, tc.path, tc.body, tc.headers)
		requireNoStore(t, tc.method+" "+tc.path, got, http.StatusForbidden)
		if code, _ := got.errorBody(t); code != "FORBIDDEN" {
			t.Fatalf("%s %s: code %q", tc.method, tc.path, code)
		}
	}
}

// Authorization runs before ID validation and lookup: a user without the
// permission gets 403 for a malformed or unknown id, a user with it gets 400/404.
func TestAuthorizationRunsBeforeIDValidation(t *testing.T) {
	const unknownID = "99999999-9999-4999-8999-999999999999"
	for _, tc := range []struct {
		method, body string
		perm         rbac.Permission
		headers      map[string]string
	}{
		{"GET", "", rbac.ContentRead, readHeaders},
		{"PATCH", `{"title":"x"}`, rbac.ContentUpdate, writeHeaders},
		{"DELETE", "", rbac.ContentDelete, writeHeaders},
	} {
		for id, permitted := range map[string]int{"not-a-uuid": 400, unknownID: 404} {
			path := "/api/v1/contents/" + id
			got := do(newRouterWith(withEntry(), grant()), tc.method, path, tc.body, tc.headers)
			if code, _ := got.errorBody(t); got.status != 403 || code != "FORBIDDEN" {
				t.Fatalf("%s %s without permission: %d %s", tc.method, id, got.status, got.raw)
			}
			got = do(newRouterWith(withEntry(), grant(tc.perm)), tc.method, path, tc.body, tc.headers)
			if got.status != permitted {
				t.Fatalf("%s %s with permission: %d want %d", tc.method, id, got.status, permitted)
			}
		}
	}
}

// CSRF and Origin run before the authorizer: a rejection there never asks it.
func TestCSRFRejectionDoesNotConsultAuthorizer(t *testing.T) {
	for _, tc := range routeCases()[2:] {
		for name, drop := range map[string]func(map[string]string){
			"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
			"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
			"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
			"no origin":     func(h map[string]string) { delete(h, "Origin") },
		} {
			t.Run(tc.method+" "+name, func(t *testing.T) {
				headers := map[string]string{}
				for k, v := range tc.headers {
					headers[k] = v
				}
				drop(headers)
				authz := grantAllContent()
				got := do(newRouterWith(withEntry(), authz), tc.method, tc.path, tc.body, headers)
				if code, _ := got.errorBody(t); got.status != 403 || code != "FORBIDDEN" {
					t.Fatalf("%d %s", got.status, got.raw)
				}
				if len(authz.asked) != 0 {
					t.Fatalf("authorizer was asked %v before CSRF passed", authz.asked)
				}
			})
		}
	}
}

func TestUnauthenticatedDoesNotConsultAuthorizer(t *testing.T) {
	authz := grantAllContent()
	router := newRouterWith(withEntry(), authz)
	for _, tc := range routeCases() {
		got := do(router, tc.method, tc.path, tc.body, map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin})
		if got.status != 401 {
			t.Fatalf("%s %s: %d", tc.method, tc.path, got.status)
		}
	}
	if len(authz.asked) != 0 {
		t.Fatalf("authorizer asked %v without a session", authz.asked)
	}
}

func TestAuthorizerErrorFailsClosed(t *testing.T) {
	for _, tc := range routeCases() {
		repo := withEntry()
		authz := grantAllContent()
		authz.err = errors.New("database down")
		got := do(newRouterWith(repo, authz), tc.method, tc.path, tc.body, tc.headers)
		if code, _ := got.errorBody(t); got.status != 500 || code != "INTERNAL_ERROR" {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, got.status, got.raw)
		}
		if strings.Contains(got.raw, "database down") || repo.listed || repo.creates+repo.updates+repo.deletes != 0 {
			t.Fatalf("%s %s leaked or reached the repository: %s", tc.method, tc.path, got.raw)
		}
	}
}

func (r *memoryRepo) Undelete(_ context.Context, id string) (content.Content, error) {
	for i, c := range r.items {
		if c.ID == id && r.deleted[id] {
			delete(r.deleted, id)
			c.UpdatedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			r.items[i] = c
			return c, nil
		}
	}
	return content.Content{}, content.ErrNotFound
}

func (r *memoryRepo) Purge(_ context.Context, id string) error {
	for i, c := range r.items {
		if c.ID == id && r.deleted[id] {
			if r.referenced[id] {
				return content.ErrReferenced
			}
			r.items = append(r.items[:i], r.items[i+1:]...)
			delete(r.deleted, id)
			return nil
		}
	}
	return content.ErrNotFound
}

func (r *memoryRepo) ListDeleted(_ context.Context, page, perPage int) (content.DeletedListResult, error) {
	var all []content.DeletedContent
	for _, c := range r.items {
		if r.deleted[c.ID] {
			all = append(all, content.DeletedContent{Content: c, DeletedAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
		}
	}
	start := min((page-1)*perPage, len(all))
	end := min(start+perPage, len(all))
	return content.DeletedListResult{Items: all[start:end], Total: len(all)}, nil
}
