package contenthttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

// publicFake is a handwritten content.PublicRepository over published entries.
type publicFake struct {
	items     []content.Content // already in published_at DESC, id DESC order
	err       error
	listCalls int
	slugCalls int
	page      int
	perPage   int
}

func (f *publicFake) ListPublished(_ context.Context, page, perPage int) (content.ListResult, error) {
	f.listCalls++
	f.page, f.perPage = page, perPage
	if f.err != nil {
		return content.ListResult{}, f.err
	}
	start := min((page-1)*perPage, len(f.items))
	end := min(start+perPage, len(f.items))
	return content.ListResult{Items: slices.Clone(f.items[start:end]), Total: len(f.items)}, nil
}

func (f *publicFake) PublishedBySlug(_ context.Context, slug string) (content.Content, error) {
	f.slugCalls++
	if f.err != nil {
		return content.Content{}, f.err
	}
	for _, c := range f.items {
		if c.Slug == slug {
			return c, nil
		}
	}
	return content.Content{}, content.ErrNotFound
}

func publicEntry(n int) content.Content {
	// A non-UTC zone proves the adapter renders UTC. The extra fields must not
	// reach the response.
	published := time.Date(2026, 11, 20, 8, 0, 0, 0, time.FixedZone("ICT", 7*3600)).Add(-time.Duration(n) * time.Hour)
	scheduled := published.Add(time.Hour)
	return content.Content{
		ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", n), Title: fmt.Sprintf("Title %d", n),
		Slug: fmt.Sprintf("slug-%d", n), Body: fmt.Sprintf("body %d", n), Status: content.StatusPublished,
		CreatedAt: published, UpdatedAt: published, ScheduledAt: &scheduled, PublishedAt: &published,
	}
}

func publicEntries(n int) []content.Content {
	items := make([]content.Content, n)
	for i := range items {
		items[i] = publicEntry(i + 1)
	}
	return items
}

func newPublicRouter(repo *publicFake, logs *bytes.Buffer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	var out bytes.Buffer
	if logs == nil {
		logs = &out
	}
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(logs, nil))))
	NewPublic(content.NewPublicService(repo)).Register(router.Group("/api/v1"))
	return router
}

const publicBase = "/api/v1/public/contents"

func mustNoStore(t *testing.T, r reply) {
	t.Helper()
	if got := r.header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q on %d %s", got, r.status, r.raw)
	}
}

func TestPublicListShape(t *testing.T) {
	repo := &publicFake{items: publicEntries(3)}
	got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase, "", nil)
	if got.status != http.StatusOK {
		t.Fatalf("status %d %s", got.status, got.raw)
	}
	mustNoStore(t, got)
	var body struct {
		Data struct {
			Items      []map[string]any `json:"items"`
			Pagination map[string]int   `json:"pagination"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if len(body.Data.Items) != 3 {
		t.Fatalf("items: %s", got.raw)
	}
	for _, item := range body.Data.Items {
		keys := make([]string, 0, len(item))
		for k := range item {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"body", "id", "published_at", "slug", "title"}; !reflect.DeepEqual(keys, want) {
			t.Fatalf("item keys = %v, want %v", keys, want)
		}
	}
	first := body.Data.Items[0]
	if first["id"] != "00000000-0000-4000-8000-000000000001" || first["title"] != "Title 1" ||
		first["slug"] != "slug-1" || first["body"] != "body 1" || first["published_at"] != "2026-11-20T00:00:00Z" {
		t.Fatalf("first item: %v", first)
	}
	if want := map[string]int{"page": 1, "per_page": 20, "total": 3, "total_pages": 1}; !reflect.DeepEqual(body.Data.Pagination, want) {
		t.Fatalf("pagination = %v", body.Data.Pagination)
	}
	if repo.page != 1 || repo.perPage != 20 {
		t.Fatalf("defaults: page %d per_page %d", repo.page, repo.perPage)
	}
}

func TestPublicListEmptyIsArray(t *testing.T) {
	got := do(newPublicRouter(&publicFake{}, nil), http.MethodGet, publicBase, "", nil)
	if got.status != http.StatusOK || !strings.Contains(got.raw, `"items":[]`) ||
		!strings.Contains(got.raw, `"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}`) {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	mustNoStore(t, got)
}

func TestPublicListPageBeyondLastReturnsEmptyItems(t *testing.T) {
	got := do(newPublicRouter(&publicFake{items: publicEntries(5)}, nil), http.MethodGet, publicBase+"?page=9&per_page=2", "", nil)
	if got.status != http.StatusOK || !strings.Contains(got.raw, `"items":[]`) ||
		!strings.Contains(got.raw, `"pagination":{"page":9,"per_page":2,"total":5,"total_pages":3}`) {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	mustNoStore(t, got)
}

func TestPublicListPagination(t *testing.T) {
	repo := &publicFake{items: publicEntries(5)}
	got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase+"?page=2&per_page=2", "", nil)
	var body struct {
		Data struct {
			Items      []publicResponse `json:"items"`
			Pagination pagination       `json:"pagination"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if len(body.Data.Items) != 2 || body.Data.Items[0].Slug != "slug-3" || body.Data.Pagination != (pagination{2, 2, 5, 3}) {
		t.Fatalf("%s", got.raw)
	}
}

func TestPublicListQueryErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		query string
		want  []apperror.FieldError
	}{
		"page text":        {"page=abc", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page empty":       {"page=", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"page float":       {"page=1.5", []apperror.FieldError{{Field: "page", Code: "type"}}},
		"per_page text":    {"per_page=x", []apperror.FieldError{{Field: "per_page", Code: "type"}}},
		"per_page empty":   {"per_page=", []apperror.FieldError{{Field: "per_page", Code: "type"}}},
		"page zero":        {"page=0", []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page negative":    {"page=-3", []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page too large":   {"page=10000001", []apperror.FieldError{{Field: "page", Code: "max"}}},
		"per_page zero":    {"per_page=0", []apperror.FieldError{{Field: "per_page", Code: "min"}}},
		"per_page too big": {"per_page=101", []apperror.FieldError{{Field: "per_page", Code: "max"}}},
		"both type":        {"page=a&per_page=b", []apperror.FieldError{{Field: "page", Code: "type"}, {Field: "per_page", Code: "type"}}},
		"type and range":   {"page=a&per_page=0", []apperror.FieldError{{Field: "page", Code: "type"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &publicFake{items: publicEntries(2)}
			got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase+"?"+tc.query, "", nil)
			code, details := got.errorBody(t)
			if got.status != http.StatusBadRequest || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, tc.want) {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			mustNoStore(t, got)
			if repo.listCalls != 0 {
				t.Fatal("invalid query reached the repository")
			}
		})
	}
}

func TestPublicListIgnoresOtherParameters(t *testing.T) {
	const categoryID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	baseline := do(newPublicRouter(&publicFake{items: publicEntries(4)}, nil), http.MethodGet, publicBase, "", nil)
	for _, query := range []string{
		"status=draft", "status=archived", "status=", "status=bogus",
		"sort=title", "sort=bogus", "order=asc", "order=bogus", "order=",
		"category_id=" + categoryID, "category_id=not-a-uuid", "tag_id=", "tag_id=x",
		"unknown=1&" + url.Values{"status": {"scheduled"}}.Encode(),
	} {
		repo := &publicFake{items: publicEntries(4)}
		got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase+"?"+query, "", nil)
		if got.status != http.StatusOK || got.raw != baseline.raw {
			t.Fatalf("query %q changed the response: %d %s", query, got.status, got.raw)
		}
		mustNoStore(t, got)
		if repo.page != 1 || repo.perPage != 20 {
			t.Fatalf("query %q reached the repository as page %d per_page %d", query, repo.page, repo.perPage)
		}
	}
}

func TestPublicDetailShape(t *testing.T) {
	repo := &publicFake{items: publicEntries(2)}
	got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase+"/slug-2", "", nil)
	if got.status != http.StatusOK {
		t.Fatalf("status %d %s", got.status, got.raw)
	}
	mustNoStore(t, got)
	var body struct {
		Data map[string]any `json:"data"`
	}
	got.decode(t, &body)
	want := map[string]any{
		"id": "00000000-0000-4000-8000-000000000002", "title": "Title 2", "slug": "slug-2",
		"body": "body 2", "published_at": "2026-11-19T23:00:00Z",
	}
	if !reflect.DeepEqual(body.Data, want) {
		t.Fatalf("data = %v, want %v", body.Data, want)
	}
}

func TestPublicDetailMissesAreIdentical(t *testing.T) {
	long := strings.Repeat("a", 256)
	var wantRaw map[string]any
	for name, slug := range map[string]string{
		"unknown": "no-such-slug", "uppercase": "Slug-1", "underscore": "a_b", "encoded space": "a%20b",
		"dot": "a.b", "too long": long, "non ascii": "caf%C3%A9",
	} {
		t.Run(name, func(t *testing.T) {
			repo := &publicFake{items: publicEntries(1)}
			got := do(newPublicRouter(repo, nil), http.MethodGet, publicBase+"/"+slug, "", nil)
			if got.status != http.StatusNotFound {
				t.Fatalf("status %d %s", got.status, got.raw)
			}
			mustNoStore(t, got)
			var body struct {
				Error     map[string]any `json:"error"`
				RequestID string         `json:"request_id"`
			}
			got.decode(t, &body)
			if body.RequestID == "" {
				t.Fatalf("no request_id: %s", got.raw)
			}
			if _, has := body.Error["details"]; has {
				t.Fatalf("404 must not carry details: %s", got.raw)
			}
			if body.Error["code"] != "NOT_FOUND" {
				t.Fatalf("code: %s", got.raw)
			}
			if wantRaw == nil {
				wantRaw = body.Error
			} else if !reflect.DeepEqual(body.Error, wantRaw) {
				t.Fatalf("error differs: %v vs %v", body.Error, wantRaw)
			}
			if strings.Contains(got.raw, slug) && slug != "" {
				t.Fatalf("response echoes the slug: %s", got.raw)
			}
		})
	}
}

func TestPublicDetailBadShapeSkipsRepository(t *testing.T) {
	repo := &publicFake{items: publicEntries(1)}
	router := newPublicRouter(repo, nil)
	do(router, http.MethodGet, publicBase+"/Bad_Slug", "", nil)
	do(router, http.MethodGet, publicBase+"/"+strings.Repeat("a", 256), "", nil)
	if repo.slugCalls != 0 {
		t.Fatal("malformed slug reached the repository")
	}
	do(router, http.MethodGet, publicBase+"/missing", "", nil)
	if repo.slugCalls != 1 {
		t.Fatalf("slugCalls = %d", repo.slugCalls)
	}
}

func TestPublicRepositoryFailureIs500WithoutDetail(t *testing.T) {
	for _, target := range []string{publicBase, publicBase + "/slug-1"} {
		repo := &publicFake{items: publicEntries(1), err: errors.New("driver detail secret-value")}
		got := do(newPublicRouter(repo, nil), http.MethodGet, target, "", nil)
		code, _ := got.errorBody(t)
		if got.status != http.StatusInternalServerError || code != "INTERNAL_ERROR" || strings.Contains(got.raw, "secret-value") {
			t.Fatalf("%s: %d %s", target, got.status, got.raw)
		}
		mustNoStore(t, got)
	}
}

func TestPublicDetailNeverLogsSlug(t *testing.T) {
	var logs bytes.Buffer
	router := newPublicRouter(&publicFake{err: errors.New("boom")}, &logs)
	do(router, http.MethodGet, publicBase+"/secret-slug-value", "", nil)
	do(router, http.MethodGet, publicBase+"/Secret_Slug_Value", "", nil)
	if strings.Contains(strings.ToLower(logs.String()), "secret-slug-value") || strings.Contains(strings.ToLower(logs.String()), "secret_slug_value") {
		t.Fatalf("slug appears in logs: %s", logs.String())
	}
}

func TestPublicRoutesAreReadOnlyAndOpen(t *testing.T) {
	// The handler is built without auth, CSRF or authorizer, so a request with
	// no session and a bogus cookie both succeed.
	router := newPublicRouter(&publicFake{items: publicEntries(1)}, nil)
	for _, headers := range []map[string]string{nil, {"Cookie": "golang_core_session=bogus"}} {
		if got := do(router, http.MethodGet, publicBase, "", headers); got.status != http.StatusOK {
			t.Fatalf("list: %d %s", got.status, got.raw)
		}
		if got := do(router, http.MethodGet, publicBase+"/slug-1", "", headers); got.status != http.StatusOK {
			t.Fatalf("detail: %d %s", got.status, got.raw)
		}
	}
	var routes []string
	for _, r := range router.Routes() {
		routes = append(routes, r.Method+" "+r.Path)
	}
	slices.Sort(routes)
	if want := []string{"GET /api/v1/public/contents", "GET /api/v1/public/contents/:slug"}; !reflect.DeepEqual(routes, want) {
		t.Fatalf("routes = %v", routes)
	}
}

func TestPublicResponseHasExactlyFiveFields(t *testing.T) {
	raw, err := json.Marshal(presentPublic(publicEntry(1)))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || len(m) != 5 {
		t.Fatalf("%s (%v)", raw, err)
	}
}
