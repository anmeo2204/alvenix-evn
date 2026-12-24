package taxonomyhttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const tagBase = "/api/v1/tags"

// tagMemoryRepo is an in-memory taxonomy.Repository for the tag methods. The
// embedded nil interface makes any category or content-link call panic.
type tagMemoryRepo struct {
	taxonomy.Repository
	tags   []taxonomy.Tag
	err    error // returned by every tag method when set
	writes int   // Create, Update and Delete calls that reached the repository
	reads  int
	tick   int
}

func (r *tagMemoryRepo) seed(id, name, slug string) {
	r.tags = append(r.tags, taxonomy.Tag{ID: id, Name: name, Slug: slug, CreatedAt: created0, UpdatedAt: created0})
}

func (r *tagMemoryRepo) find(id string) int {
	for i, t := range r.tags {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (r *tagMemoryRepo) CreateTag(_ context.Context, t taxonomy.Tag) (taxonomy.Tag, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Tag{}, r.err
	}
	for _, other := range r.tags {
		if other.Slug == t.Slug {
			return taxonomy.Tag{}, taxonomy.ErrTagSlugTaken
		}
	}
	t.ID = idN(len(r.tags) + 1)
	t.CreatedAt, t.UpdatedAt = created0, created0
	r.tags = append(r.tags, t)
	return t, nil
}

func (r *tagMemoryRepo) TagByID(_ context.Context, id string) (taxonomy.Tag, error) {
	r.reads++
	if r.err != nil {
		return taxonomy.Tag{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.tags[i], nil
	}
	return taxonomy.Tag{}, taxonomy.ErrTagNotFound
}

func (r *tagMemoryRepo) ListTags(_ context.Context, limit, offset int) ([]taxonomy.Tag, int, error) {
	r.reads++
	if r.err != nil {
		return nil, 0, r.err
	}
	all := append([]taxonomy.Tag{}, r.tags...)
	sort.Slice(all, func(i, j int) bool {
		if all[i].Name != all[j].Name {
			return all[i].Name < all[j].Name
		}
		return all[i].ID < all[j].ID
	})
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *tagMemoryRepo) UpdateTag(_ context.Context, id string, u taxonomy.TagUpdate) (taxonomy.Tag, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Tag{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.Tag{}, taxonomy.ErrTagNotFound
	}
	if u.Slug != nil {
		for j, other := range r.tags {
			if j != i && other.Slug == *u.Slug {
				return taxonomy.Tag{}, taxonomy.ErrTagSlugTaken
			}
		}
	}
	t := r.tags[i]
	if u.Name != nil {
		t.Name = *u.Name
	}
	if u.Slug != nil {
		t.Slug = *u.Slug
	}
	r.tick++
	t.UpdatedAt = created0.Add(time.Duration(r.tick) * time.Hour)
	r.tags[i] = t
	return t, nil
}

func (r *tagMemoryRepo) DeleteTag(_ context.Context, id string) error {
	r.writes++
	if r.err != nil {
		return r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.ErrTagNotFound
	}
	r.tags = append(r.tags[:i], r.tags[i+1:]...)
	return nil
}

func tagRouter(repo *tagMemoryRepo) *gin.Engine {
	return tagRouterWith(repo, grant(rbac.TagsList, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete))
}

func tagRouterWith(repo *tagMemoryRepo, authz rbachttp.Authorizer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	NewTagHandler(taxonomy.NewTagService(repo), fakeAuth, fakeCSRF, authz).Register(router.Group("/api/v1"))
	return router
}

func tget(router *gin.Engine, path string) reply {
	return do(router, "GET", tagBase+path, "", readHeaders)
}
func tpost(router *gin.Engine, body string) reply {
	return do(router, "POST", tagBase, body, writeHeaders)
}
func tpatch(router *gin.Engine, id, body string) reply {
	return do(router, "PATCH", tagBase+"/"+id, body, writeHeaders)
}
func tdel(router *gin.Engine, id string) reply {
	return do(router, "DELETE", tagBase+"/"+id, "", writeHeaders)
}

// threeTags seeds Go(1), Rust(2) and Zig(3).
func threeTags() *tagMemoryRepo {
	r := &tagMemoryRepo{}
	r.seed(idN(1), "Go", "go")
	r.seed(idN(2), "Rust", "rust")
	r.seed(idN(3), "Zig", "zig")
	return r
}

func TestTagRoutesRequireSession(t *testing.T) {
	repo := threeTags()
	router := tagRouter(repo)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", tagBase, ""},
		{"GET", tagBase + "/" + idN(1), ""},
		{"POST", tagBase, `{"name":"n","slug":"s"}`},
		{"PATCH", tagBase + "/" + idN(1), `{"name":"n"}`},
		{"DELETE", tagBase + "/" + idN(1), ""},
	} {
		// Without a session even a valid CSRF pair gets 401, not 403.
		got := do(router, tc.method, tc.path, tc.body, map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin})
		got.requireError(t, 401, "UNAUTHORIZED")
	}
	if repo.writes != 0 || repo.reads != 0 {
		t.Fatal("unauthenticated request reached the repository")
	}
}

func TestTagWritesRequireCSRFAndOrigin(t *testing.T) {
	for name, drop := range map[string]func(map[string]string){
		"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
		"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
		"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
		"no origin":     func(h map[string]string) { delete(h, "Origin") },
		"referer only":  func(h map[string]string) { delete(h, "Origin"); h["Referer"] = testOrigin + "/admin" },
	} {
		for _, tc := range []struct{ method, path, body string }{
			{"POST", tagBase, `{"name":"n","slug":"s"}`},
			{"PATCH", tagBase + "/" + idN(1), `{"name":"n"}`},
			{"DELETE", tagBase + "/" + idN(3), ""},
		} {
			t.Run(name+" "+tc.method, func(t *testing.T) {
				repo, authz := threeTags(), grant(rbac.TagsList, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete)
				headers := map[string]string{}
				for k, v := range writeHeaders {
					headers[k] = v
				}
				drop(headers)
				got := do(tagRouterWith(repo, authz), tc.method, tc.path, tc.body, headers)
				got.requireError(t, 403, "FORBIDDEN")
				if repo.writes != 0 || len(authz.asked) != 0 {
					t.Fatalf("writes=%d asked=%v", repo.writes, authz.asked)
				}
			})
		}
	}
	// GET stays CSRF-free.
	if got := tget(tagRouter(&tagMemoryRepo{}), ""); got.status != 200 {
		t.Fatalf("GET without CSRF: %d", got.status)
	}
}

func TestTagRoutesAskTheirPermission(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		perm                     rbac.Permission
		ok                       int
	}{
		{"list", "GET", tagBase, "", rbac.TagsList, 200},
		{"get", "GET", tagBase + "/" + idN(3), "", rbac.TagsRead, 200},
		{"post", "POST", tagBase, `{"name":"n","slug":"s"}`, rbac.TagsCreate, 201},
		{"patch", "PATCH", tagBase + "/" + idN(3), `{"name":"n"}`, rbac.TagsUpdate, 200},
		{"delete", "DELETE", tagBase + "/" + idN(3), "", rbac.TagsDelete, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Holding only the other permission is not enough, and the
			// category permissions do not count.
			others := []rbac.Permission{rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder}
			for _, p := range []rbac.Permission{rbac.TagsList, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete} {
				if p != tc.perm {
					others = append(others, p)
				}
			}
			repo, authz := threeTags(), grant(others...)
			got := do(tagRouterWith(repo, authz), tc.method, tc.path, tc.body, writeHeaders)
			got.requireError(t, 403, "FORBIDDEN")
			if !reflect.DeepEqual(authz.asked, []rbac.Permission{tc.perm}) || repo.writes != 0 || repo.reads != 0 {
				t.Fatalf("asked=%v writes=%d reads=%d", authz.asked, repo.writes, repo.reads)
			}
			ok := do(tagRouterWith(threeTags(), grant(tc.perm)), tc.method, tc.path, tc.body, writeHeaders)
			if ok.status != tc.ok {
				t.Fatalf("with %s: %d %s", tc.perm, ok.status, ok.raw)
			}
			ok.requireNoStore(t)
		})
	}
}

// A user without permission gets 403 before :id is validated or looked up.
func TestTagPermissionIsCheckedBeforeID(t *testing.T) {
	repo := threeTags()
	router := tagRouterWith(repo, grant())
	for _, id := range []string{"nope", unknownID} {
		tget(router, "/"+id).requireError(t, 403, "FORBIDDEN")
		tpatch(router, id, `{"name":"n"}`).requireError(t, 403, "FORBIDDEN")
		tdel(router, id).requireError(t, 403, "FORBIDDEN")
	}
	if repo.reads != 0 || repo.writes != 0 {
		t.Fatal("forbidden request reached the repository")
	}
}

func TestTagAuthorizerFailureIs500(t *testing.T) {
	authz := &fakeAuthz{err: errors.New("db password=hunter2")}
	for _, got := range []reply{
		do(tagRouterWith(threeTags(), authz), "GET", tagBase, "", readHeaders),
		do(tagRouterWith(threeTags(), authz), "POST", tagBase, `{"name":"n","slug":"s"}`, writeHeaders),
	} {
		got.requireError(t, 500, "INTERNAL_ERROR")
		if strings.Contains(got.raw, "hunter2") {
			t.Fatalf("detail leaked: %s", got.raw)
		}
	}
}

func TestTagRepositoryFailureIs500(t *testing.T) {
	repo := threeTags()
	repo.err = errors.New("connection to 10.0.0.1 refused")
	router := tagRouter(repo)
	for _, got := range []reply{
		tget(router, ""), tget(router, "/"+idN(1)),
		tpost(router, `{"name":"n","slug":"s"}`), tpatch(router, idN(1), `{"name":"n"}`), tdel(router, idN(1)),
	} {
		got.requireError(t, 500, "INTERNAL_ERROR")
		if strings.Contains(got.raw, "10.0.0.1") {
			t.Fatalf("detail leaked: %s", got.raw)
		}
	}
}

func TestTagCreate(t *testing.T) {
	repo := threeTags()
	router := tagRouter(repo)
	got := tpost(router, `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","parent_id":"`+idN(1)+`","created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z","extra":{"x":[1]},"name":"  Hello  ","slug":"hello"}`)
	if got.status != 201 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	d := body.Data
	if len(d) != 5 || d["name"] != "Hello" || d["slug"] != "hello" {
		t.Fatalf("data: %v", d)
	}
	if _, ok := d["parent_id"]; ok {
		t.Fatalf("parent_id in tag: %s", got.raw)
	}
	if id := d["id"].(string); id == "ffffffff-ffff-4fff-8fff-ffffffffffff" || len(id) != 36 {
		t.Fatalf("id: %v", d["id"])
	}
	for _, f := range []string{"created_at", "updated_at"} {
		if ts, _ := d[f].(string); ts != "2026-11-14T12:47:51Z" {
			t.Fatalf("%s = %q, want UTC", f, ts)
		}
	}
	if len(repo.tags) != 4 || repo.tags[3].Name != "Hello" {
		t.Fatalf("tags=%+v", repo.tags)
	}
}

func TestTagCreateValidation(t *testing.T) {
	secret := "SECRET-CLIENT-VALUE"
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"missing name":    {`{"slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"null name":       {`{"name":null,"slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"blank name":      {`{"name":" \t ","slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"256 char name":   {`{"name":"` + strings.Repeat("x", 256) + `","slug":"a"}`, []apperror.FieldError{fieldErr("name", "max")}},
		"NUL name":        {`{"name":"a\u0000b","slug":"a"}`, []apperror.FieldError{fieldErr("name", "format")}},
		"name wrong type": {`{"name":123,"slug":"a"}`, []apperror.FieldError{fieldErr("name", "type")}},
		"name object":     {`{"name":{"k":"` + secret + `"},"slug":"a"}`, []apperror.FieldError{fieldErr("name", "type")}},
		"missing slug":    {`{"name":"n"}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"null slug":       {`{"name":"n","slug":null}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"empty slug":      {`{"name":"n","slug":""}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"slug uppercase":  {`{"name":"n","slug":"Abc` + secret + `"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug underscore": {`{"name":"n","slug":"a_b"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug space":      {`{"name":"n","slug":" a"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug unicode":    {`{"name":"n","slug":"café"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"256 char slug":   {`{"name":"n","slug":"` + strings.Repeat("a", 256) + `"}`, []apperror.FieldError{fieldErr("slug", "max")}},
		"slug wrong type": {`{"name":"n","slug":true}`, []apperror.FieldError{fieldErr("slug", "type")}},
		"empty object":    {`{}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "required")}},
		"both wrong":      {`{"name":"","slug":"A"}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "format")}},
		"both type":       {`{"name":1,"slug":2}`, []apperror.FieldError{fieldErr("name", "type"), fieldErr("slug", "type")}},
		// parent_id is not a tag field: it is ignored, whatever it holds.
		"ignored parent": {`{"name":"","slug":"a","parent_id":42}`, []apperror.FieldError{fieldErr("name", "required")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &tagMemoryRepo{}
			got := tpost(tagRouter(repo), tc.body)
			got.requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if repo.writes != 0 || strings.Contains(got.raw, secret) {
				t.Fatalf("writes=%d body=%s", repo.writes, got.raw)
			}
		})
	}
	for name, body := range map[string]string{"empty body": "", "malformed": `{"name":`, "null": "null", "array": `[]`, "string": `"x"`, "two values": `{"name":"n","slug":"a"}{}`} {
		t.Run(name, func(t *testing.T) {
			repo := &tagMemoryRepo{}
			tpost(tagRouter(repo), body).requireError(t, 400, "VALIDATION_ERROR")
			if repo.writes != 0 {
				t.Fatalf("%s reached the repository", name)
			}
		})
	}
}

func TestTagBodyLimit(t *testing.T) {
	const limit = 1 << 20
	prefix, suffix := `{"name":"n","slug":"big","extra":"`, `"}`
	exact := prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)) + suffix
	if len(exact) != limit {
		t.Fatalf("test body is %d bytes", len(exact))
	}
	if got := tpost(tagRouter(&tagMemoryRepo{}), exact); got.status != 201 {
		t.Fatalf("body of exactly 1 MiB: %d %.200s", got.status, got.raw)
	}
	over := exact[:len(exact)-2] + "x" + suffix
	repo := threeTags()
	tpost(tagRouter(repo), over).requireError(t, 400, "VALIDATION_ERROR")
	tpatch(tagRouter(repo), idN(1), over).requireError(t, 400, "VALIDATION_ERROR")
	if repo.writes != 0 {
		t.Fatal("oversized body reached the repository")
	}
}

func TestTagCreateConflict(t *testing.T) {
	repo := threeTags()
	got := tpost(tagRouter(repo), `{"name":"x","slug":"go"}`)
	got.requireError(t, 409, "CONFLICT")
	if len(repo.tags) != 3 || !strings.Contains(got.raw, "Slug already exists") {
		t.Fatalf("tags=%d body=%s", len(repo.tags), got.raw)
	}
}

func TestTagGet(t *testing.T) {
	repo := &tagMemoryRepo{}
	repo.tags = []taxonomy.Tag{{
		ID: idN(1), Name: "Name", Slug: "name",
		CreatedAt: time.Date(2026, 1, 2, 10, 4, 5, 0, zone), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}}
	router := tagRouter(repo)
	got := tget(router, "/"+strings.ToUpper(idN(1)))
	want := `{"data":{"id":"` + idN(1) + `","name":"Name","slug":"name","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T03:04:05Z"}}`
	if got.status != 200 || got.raw != want {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	tget(router, "/"+unknownID).requireError(t, 404, "NOT_FOUND")
	for _, id := range []string{"abc", "123", idN(1) + "0", "title;DROP%20TABLE", "tree"} {
		tget(router, "/"+id).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
	}
}

func seededTags(n int) *tagMemoryRepo {
	repo := &tagMemoryRepo{}
	for i := 1; i <= n; i++ {
		repo.seed(idN(i), fmt.Sprintf("n%02d", i), fmt.Sprintf("s%d", i))
	}
	return repo
}

func TestTagListEnvelopeAndOrder(t *testing.T) {
	repo := &tagMemoryRepo{}
	repo.seed(idN(1), "b", "s1")
	repo.seed(idN(2), "a", "s2")
	repo.seed(idN(3), "B", "s3")
	repo.seed(idN(4), "B", "s4")
	got := tget(tagRouter(repo), "?per_page=3")
	var body struct {
		Data struct {
			Items      []map[string]any `json:"items"`
			Pagination map[string]int   `json:"pagination"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if got.status != 200 || len(body.Data.Items) != 3 || len(body.Data.Items[0]) != 5 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	// Byte order puts "B" before "a"; equal names order by id.
	var order []string
	for _, item := range body.Data.Items {
		order = append(order, item["id"].(string))
	}
	if want := []string{idN(3), idN(4), idN(2)}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order: %v want %v", order, want)
	}
	if want := map[string]int{"page": 1, "per_page": 3, "total": 4, "total_pages": 2}; !reflect.DeepEqual(body.Data.Pagination, want) {
		t.Fatalf("pagination %v", body.Data.Pagination)
	}
	got.requireNoStore(t)
}

func TestTagListDefaultsEmptyAndBeyondLastPage(t *testing.T) {
	got := tget(tagRouter(seededTags(45)), "")
	var body struct {
		Data struct {
			Items      []any          `json:"items"`
			Pagination map[string]int `json:"pagination"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if want := map[string]int{"page": 1, "per_page": 20, "total": 45, "total_pages": 3}; len(body.Data.Items) != 20 || !reflect.DeepEqual(body.Data.Pagination, want) {
		t.Fatalf("defaults: %d %.200s", got.status, got.raw)
	}
	empty := tget(tagRouter(&tagMemoryRepo{}), "")
	if want := `{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}`; empty.status != 200 || empty.raw != want {
		t.Fatalf("empty: %d %s", empty.status, empty.raw)
	}
	beyond := tget(tagRouter(seededTags(5)), "?page=4&per_page=2")
	if want := `{"data":{"items":[],"pagination":{"page":4,"per_page":2,"total":5,"total_pages":3}}}`; beyond.status != 200 || beyond.raw != want {
		t.Fatalf("beyond: %d %s", beyond.status, beyond.raw)
	}
	if got := tget(tagRouter(seededTags(1)), "?per_page=100&page=10000000"); got.status != 200 {
		t.Fatalf("limits: %d %s", got.status, got.raw)
	}
}

func TestTagListValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		query  string
		fields []apperror.FieldError
	}{
		"page zero":      {"page=0", []apperror.FieldError{fieldErr("page", "min")}},
		"page negative":  {"page=-3", []apperror.FieldError{fieldErr("page", "min")}},
		"page text":      {"page=abc", []apperror.FieldError{fieldErr("page", "type")}},
		"page empty":     {"page=", []apperror.FieldError{fieldErr("page", "type")}},
		"page float":     {"page=1.5", []apperror.FieldError{fieldErr("page", "type")}},
		"page overflow":  {"page=99999999999999999999", []apperror.FieldError{fieldErr("page", "type")}},
		"page above max": {"page=10000001", []apperror.FieldError{fieldErr("page", "max")}},
		"per_page zero":  {"per_page=0", []apperror.FieldError{fieldErr("per_page", "min")}},
		"per_page 101":   {"per_page=101", []apperror.FieldError{fieldErr("per_page", "max")}},
		"per_page text":  {"per_page=many", []apperror.FieldError{fieldErr("per_page", "type")}},
		"both text":      {"page=a&per_page=b", []apperror.FieldError{fieldErr("page", "type"), fieldErr("per_page", "type")}},
		"both range":     {"page=0&per_page=101", []apperror.FieldError{fieldErr("page", "min"), fieldErr("per_page", "max")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := seededTags(3)
			tget(tagRouter(repo), "?"+tc.query).requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if repo.reads != 0 {
				t.Fatal("invalid query reached the repository")
			}
		})
	}
	// Unknown parameters are ignored.
	if got := tget(tagRouter(seededTags(1)), "?sort=x&unknown=1"); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestTagPatchPartial(t *testing.T) {
	repo := threeTags()
	router := tagRouter(repo)
	before := repo.tags[1]
	got := tpatch(router, strings.ToUpper(idN(2)), `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","created_at":"2001-01-01T00:00:00Z","parent_id":"x","name":"  Renamed "}`)
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	d := body.Data
	if got.status != 200 || len(d) != 5 || d["name"] != "Renamed" || d["slug"] != "rust" || d["id"] != idN(2) {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	if d["created_at"] != "2026-11-14T12:47:51Z" || d["updated_at"] == d["created_at"] || !repo.tags[1].UpdatedAt.After(before.UpdatedAt) || !repo.tags[1].CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("timestamps: %v", d)
	}
	got = tpatch(router, idN(2), `{"slug":"rust-new"}`)
	got.decode(t, &body)
	if got.status != 200 || body.Data["slug"] != "rust-new" || body.Data["name"] != "Renamed" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got = tpatch(router, idN(2), `{"name":"Both","slug":"both"}`)
	if got.status != 200 || repo.tags[1].Name != "Both" || repo.tags[1].Slug != "both" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestTagPatchValidation(t *testing.T) {
	secret := "SECRET-CLIENT-VALUE"
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"empty object":      {`{}`, nil},
		"only unknown keys": {`{"id":"` + idN(2) + `","created_at":"x","parent_id":"y"}`, nil},
		"null name":         {`{"name":null}`, []apperror.FieldError{fieldErr("name", "required")}},
		"null slug":         {`{"slug":null}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"blank name":        {`{"name":" "}`, []apperror.FieldError{fieldErr("name", "required")}},
		"256 char name":     {`{"name":"` + strings.Repeat("x", 256) + `"}`, []apperror.FieldError{fieldErr("name", "max")}},
		"NUL name":          {`{"name":"\u0000"}`, []apperror.FieldError{fieldErr("name", "format")}},
		"name wrong type":   {`{"name":["` + secret + `"]}`, []apperror.FieldError{fieldErr("name", "type")}},
		"empty slug":        {`{"slug":""}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"slug format":       {`{"slug":"A` + secret + `"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"256 char slug":     {`{"slug":"` + strings.Repeat("a", 256) + `"}`, []apperror.FieldError{fieldErr("slug", "max")}},
		"slug wrong type":   {`{"slug":12}`, []apperror.FieldError{fieldErr("slug", "type")}},
		"null and invalid":  {`{"name":null,"slug":12}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "type")}},
		"service both":      {`{"name":"","slug":"A"}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "format")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := threeTags()
			before := append([]taxonomy.Tag{}, repo.tags...)
			got := tpatch(tagRouter(repo), idN(2), tc.body)
			got.requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if strings.Contains(got.raw, secret) || strings.Contains(got.raw, `"details"`) != (len(tc.fields) > 0) {
				t.Fatalf("body: %s", got.raw)
			}
			if repo.writes != 0 || !reflect.DeepEqual(repo.tags, before) {
				t.Fatal("rejected PATCH changed data")
			}
		})
	}
	for _, body := range []string{"", `{"name":`, "null", `[]`} {
		tpatch(tagRouter(threeTags()), idN(2), body).requireError(t, 400, "VALIDATION_ERROR")
	}
	tpatch(tagRouter(threeTags()), "nope", `{"name":"n"}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
	// A bad id is reported before an empty update.
	tpatch(tagRouter(threeTags()), "nope", `{}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
}

func TestTagPatchSlugAndNotFound(t *testing.T) {
	repo := threeTags()
	router := tagRouter(repo)
	tpatch(router, idN(2), `{"slug":"go"}`).requireError(t, 409, "CONFLICT")
	if repo.tags[1].Slug != "rust" {
		t.Fatal("conflicting PATCH changed the slug")
	}
	if got := tpatch(router, idN(2), `{"slug":"rust"}`); got.status != 200 {
		t.Fatalf("own slug: %d %s", got.status, got.raw)
	}
	tpatch(router, unknownID, `{"name":"n"}`).requireError(t, 404, "NOT_FOUND")
}

func TestTagDelete(t *testing.T) {
	repo := threeTags()
	router := tagRouter(repo)
	got := tdel(router, idN(3))
	if got.status != 204 || got.raw != "" || len(repo.tags) != 2 {
		t.Fatalf("%d %q", got.status, got.raw)
	}
	got.requireNoStore(t)
	tdel(router, idN(3)).requireError(t, 404, "NOT_FOUND")
	tdel(router, unknownID).requireError(t, 404, "NOT_FOUND")
	tdel(router, "nope").requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
	if len(repo.tags) != 2 {
		t.Fatalf("tags=%d", len(repo.tags))
	}
}
