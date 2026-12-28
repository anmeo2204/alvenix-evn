package taxonomyhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const (
	testOrigin = "http://app.test"
	csrfToken  = "csrf-test-token"
	testUserID = "11111111-1111-4111-8111-111111111111"
	unknownID  = "99999999-9999-4999-8999-999999999999"
	base       = "/api/v1/categories"
)

func idN(n int) string  { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func ptr[T any](v T) *T { return &v }

// An ICT zone proves the adapter renders UTC.
var (
	created0 = time.Date(2026, 11, 14, 19, 47, 51, 0, time.FixedZone("ICT", 7*3600))
	zone     = time.FixedZone("ICT", 7*3600)
)

// memoryRepo is an in-memory taxonomy.Repository for the category methods. The
// embedded nil interface makes any tag or content-link call panic.
type memoryRepo struct {
	taxonomy.Repository
	cats   []taxonomy.Category
	err    error // returned by every category method when set
	writes int   // Create, Update and Delete calls that reached the repository
	reads  int
	tick   int
}

func (r *memoryRepo) seed(id, name, slug string, parent *string) {
	r.cats = append(r.cats, taxonomy.Category{ID: id, Name: name, Slug: slug, ParentID: parent, CreatedAt: created0, UpdatedAt: created0})
}

func (r *memoryRepo) find(id string) int {
	for i, c := range r.cats {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func (r *memoryRepo) CreateCategory(_ context.Context, c taxonomy.Category) (taxonomy.Category, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Category{}, r.err
	}
	for _, other := range r.cats {
		if other.Slug == c.Slug {
			return taxonomy.Category{}, taxonomy.ErrCategorySlugTaken
		}
	}
	if c.ParentID != nil && r.find(*c.ParentID) < 0 {
		return taxonomy.Category{}, taxonomy.ErrParentNotFound
	}
	c.ID = idN(len(r.cats) + 1)
	c.CreatedAt, c.UpdatedAt = created0, created0
	r.cats = append(r.cats, c)
	return c, nil
}

func (r *memoryRepo) CategoryByID(_ context.Context, id string) (taxonomy.Category, error) {
	r.reads++
	if r.err != nil {
		return taxonomy.Category{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.cats[i], nil
	}
	return taxonomy.Category{}, taxonomy.ErrCategoryNotFound
}

func (r *memoryRepo) sorted() []taxonomy.Category {
	out := append([]taxonomy.Category{}, r.cats...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *memoryRepo) ListCategories(_ context.Context, limit, offset int) ([]taxonomy.Category, int, error) {
	r.reads++
	if r.err != nil {
		return nil, 0, r.err
	}
	all := r.sorted()
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *memoryRepo) AllCategories(context.Context) ([]taxonomy.Category, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	out := r.sorted()
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out, nil
}

func (r *memoryRepo) MoveCategory(_ context.Context, id string, dir taxonomy.MoveDirection) (taxonomy.Category, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Category{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.Category{}, taxonomy.ErrCategoryNotFound
	}
	if dir == taxonomy.MoveDown {
		r.cats[i].SortOrder++
	}
	return r.cats[i], nil
}

func (r *memoryRepo) UpdateCategory(_ context.Context, id string, u taxonomy.CategoryUpdate) (taxonomy.Category, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Category{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.Category{}, taxonomy.ErrCategoryNotFound
	}
	if u.Parent.Set && u.Parent.ID != nil {
		if r.find(*u.Parent.ID) < 0 {
			return taxonomy.Category{}, taxonomy.ErrParentNotFound
		}
		for cur := u.Parent.ID; cur != nil; cur = r.cats[r.find(*cur)].ParentID {
			if *cur == id {
				return taxonomy.Category{}, taxonomy.ErrCycle
			}
		}
	}
	if u.Slug != nil {
		for j, other := range r.cats {
			if j != i && other.Slug == *u.Slug {
				return taxonomy.Category{}, taxonomy.ErrCategorySlugTaken
			}
		}
	}
	c := r.cats[i]
	if u.Name != nil {
		c.Name = *u.Name
	}
	if u.Slug != nil {
		c.Slug = *u.Slug
	}
	if u.Parent.Set {
		c.ParentID = u.Parent.ID
	}
	r.tick++
	c.UpdatedAt = created0.Add(time.Duration(r.tick) * time.Hour)
	r.cats[i] = c
	return c, nil
}

func (r *memoryRepo) DeleteCategory(_ context.Context, id string) error {
	r.writes++
	if r.err != nil {
		return r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.ErrCategoryNotFound
	}
	for _, c := range r.cats {
		if c.ParentID != nil && *c.ParentID == id {
			return taxonomy.ErrCategoryHasChildren
		}
	}
	r.cats = append(r.cats[:i], r.cats[i+1:]...)
	return nil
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
}

func grant(perms ...rbac.Permission) *fakeAuthz {
	a := &fakeAuthz{granted: map[rbac.Permission]bool{}}
	for _, p := range perms {
		a.granted[p] = true
	}
	return a
}

func (a *fakeAuthz) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	a.asked = append(a.asked, p)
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

func newRouter(repo *memoryRepo) *gin.Engine {
	return newRouterWith(repo, grant(rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder))
}

func newRouterWith(repo *memoryRepo, authz rbachttp.Authorizer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	NewCategoryHandler(taxonomy.NewCategoryService(repo), fakeAuth, fakeCSRF, authz).Register(router.Group("/api/v1"))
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

// errorBody checks the error envelope has a request_id and returns its code and
// details.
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

// requireError checks status, error code, details and that every response of
// the routes is no-store.
func (r reply) requireError(t *testing.T, status int, code string, details ...apperror.FieldError) {
	t.Helper()
	gotCode, gotDetails := r.errorBody(t)
	if len(details) == 0 {
		details = nil
	}
	if r.status != status || gotCode != code || !reflect.DeepEqual(gotDetails, details) {
		t.Fatalf("got %d %s, want %d %s %v", r.status, r.raw, status, code, details)
	}
	r.requireNoStore(t)
}

func (r reply) requireNoStore(t *testing.T) {
	t.Helper()
	if v := r.header.Values("Cache-Control"); len(v) != 1 || v[0] != "no-store" {
		t.Fatalf("Cache-Control=%q (status %d)", v, r.status)
	}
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

func get(router *gin.Engine, path string) reply { return do(router, "GET", base+path, "", readHeaders) }
func post(router *gin.Engine, body string) reply {
	return do(router, "POST", base, body, writeHeaders)
}
func patch(router *gin.Engine, id, body string) reply {
	return do(router, "PATCH", base+"/"+id, body, writeHeaders)
}
func del(router *gin.Engine, id string) reply {
	return do(router, "DELETE", base+"/"+id, "", writeHeaders)
}

func fieldErr(name, code string) apperror.FieldError {
	return apperror.FieldError{Field: name, Code: code}
}

// threeLevels seeds Root(1) > Child(2) > Grandchild(3) and Other(4).
func threeLevels() *memoryRepo {
	r := &memoryRepo{}
	r.seed(idN(1), "Root", "root", nil)
	r.seed(idN(2), "Child", "child", ptr(idN(1)))
	r.seed(idN(3), "Grandchild", "grandchild", ptr(idN(2)))
	r.seed(idN(4), "Other", "other", nil)
	return r
}

func TestCategoryRoutesRequireSession(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", base, ""},
		{"GET", base + "/tree", ""},
		{"GET", base + "/" + idN(1), ""},
		{"POST", base, `{"name":"n","slug":"s"}`},
		{"PATCH", base + "/" + idN(1), `{"name":"n"}`},
		{"DELETE", base + "/" + idN(1), ""},
	} {
		// Without a session even a valid CSRF pair gets 401, not 403.
		got := do(router, tc.method, tc.path, tc.body, map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin})
		got.requireError(t, 401, "UNAUTHORIZED")
	}
	if repo.writes != 0 || repo.reads != 0 {
		t.Fatal("unauthenticated request reached the repository")
	}
}

func TestCategoryWritesRequireCSRFAndOrigin(t *testing.T) {
	for name, drop := range map[string]func(map[string]string){
		"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
		"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
		"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
		"no origin":     func(h map[string]string) { delete(h, "Origin") },
	} {
		for _, tc := range []struct{ method, path, body string }{
			{"POST", base, `{"name":"n","slug":"s"}`},
			{"PATCH", base + "/" + idN(1), `{"name":"n"}`},
			{"DELETE", base + "/" + idN(4), ""},
			{"POST", base + "/" + idN(4) + "/move", `{"direction":"up"}`},
		} {
			t.Run(name+" "+tc.method, func(t *testing.T) {
				repo, authz := threeLevels(), grant(rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder)
				headers := map[string]string{}
				for k, v := range writeHeaders {
					headers[k] = v
				}
				drop(headers)
				got := do(newRouterWith(repo, authz), tc.method, tc.path, tc.body, headers)
				got.requireError(t, 403, "FORBIDDEN")
				if repo.writes != 0 || len(authz.asked) != 0 {
					t.Fatalf("writes=%d asked=%v", repo.writes, authz.asked)
				}
			})
		}
	}
	// GET stays CSRF-free.
	if got := get(newRouter(&memoryRepo{}), ""); got.status != 200 {
		t.Fatalf("GET without CSRF: %d", got.status)
	}
}

func TestCategoryRoutesAskTheirPermission(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		perm                     rbac.Permission
		ok                       int
	}{
		{"list", "GET", base, "", rbac.CategoriesList, 200},
		{"tree", "GET", base + "/tree", "", rbac.CategoriesList, 200},
		{"get", "GET", base + "/" + idN(4), "", rbac.CategoriesRead, 200},
		{"post", "POST", base, `{"name":"n","slug":"s"}`, rbac.CategoriesCreate, 201},
		{"patch", "PATCH", base + "/" + idN(4), `{"name":"n"}`, rbac.CategoriesUpdate, 200},
		{"delete", "DELETE", base + "/" + idN(4), "", rbac.CategoriesDelete, 204},
		{"move", "POST", base + "/" + idN(4) + "/move", `{"direction":"up"}`, rbac.CategoriesReorder, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Holding every other category permission is not enough.
			var others []rbac.Permission
			for _, p := range []rbac.Permission{rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder} {
				if p != tc.perm {
					others = append(others, p)
				}
			}
			repo, authz := threeLevels(), grant(others...)
			got := do(newRouterWith(repo, authz), tc.method, tc.path, tc.body, writeHeaders)
			got.requireError(t, 403, "FORBIDDEN")
			if !reflect.DeepEqual(authz.asked, []rbac.Permission{tc.perm}) || repo.writes != 0 || repo.reads != 0 {
				t.Fatalf("asked=%v writes=%d reads=%d", authz.asked, repo.writes, repo.reads)
			}
			ok := do(newRouterWith(threeLevels(), grant(tc.perm)), tc.method, tc.path, tc.body, writeHeaders)
			if ok.status != tc.ok {
				t.Fatalf("with %s: %d %s", tc.perm, ok.status, ok.raw)
			}
			ok.requireNoStore(t)
		})
	}
}

func TestCategoryAuthorizerFailureIs500(t *testing.T) {
	authz := &fakeAuthz{err: errors.New("db password=hunter2")}
	got := do(newRouterWith(threeLevels(), authz), "GET", base, "", readHeaders)
	got.requireError(t, 500, "INTERNAL_ERROR")
	if strings.Contains(got.raw, "hunter2") {
		t.Fatalf("detail leaked: %s", got.raw)
	}
}

func TestCategoryRepositoryFailureIs500(t *testing.T) {
	repo := threeLevels()
	repo.err = errors.New("connection to 10.0.0.1 refused")
	router := newRouter(repo)
	for _, got := range []reply{
		get(router, ""), get(router, "/tree"), get(router, "/"+idN(1)),
		post(router, `{"name":"n","slug":"s"}`), patch(router, idN(1), `{"name":"n"}`), del(router, idN(1)),
	} {
		got.requireError(t, 500, "INTERNAL_ERROR")
		if strings.Contains(got.raw, "10.0.0.1") {
			t.Fatalf("detail leaked: %s", got.raw)
		}
	}
}

func TestCategoryCreateRootAndChild(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	for name, tc := range map[string]struct {
		body   string
		parent any
	}{
		"parent absent": {`{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","created_at":"2001-01-01T00:00:00Z","extra":{"x":[1]},"name":"  Hello  ","slug":"hello"}`, nil},
		"parent null":   {`{"name":"Hello","slug":"hello-2","parent_id":null}`, nil},
		"real parent":   {`{"name":"Hello","slug":"hello-3","parent_id":"` + strings.ToUpper(idN(2)) + `"}`, idN(2)},
	} {
		t.Run(name, func(t *testing.T) {
			got := post(router, tc.body)
			if got.status != 201 {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			got.requireNoStore(t)
			var body struct{ Data map[string]any }
			got.decode(t, &body)
			d := body.Data
			if len(d) != 7 || d["name"] != "Hello" || d["parent_id"] != tc.parent {
				t.Fatalf("data: %v", d)
			}
			if _, ok := d["parent_id"]; !ok {
				t.Fatalf("parent_id key missing: %s", got.raw)
			}
			if id := d["id"].(string); id == "ffffffff-ffff-4fff-8fff-ffffffffffff" || len(id) != 36 {
				t.Fatalf("id: %v", d["id"])
			}
			for _, f := range []string{"created_at", "updated_at"} {
				if ts, _ := d[f].(string); ts != "2026-11-14T12:47:51Z" {
					t.Fatalf("%s = %q, want UTC", f, ts)
				}
			}
		})
	}
	if len(repo.cats) != 7 {
		t.Fatalf("categories=%d", len(repo.cats))
	}
}

func TestCategoryCreateValidation(t *testing.T) {
	secret := "SECRET-CLIENT-VALUE"
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"missing name":      {`{"slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"null name":         {`{"name":null,"slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"blank name":        {`{"name":" \t ","slug":"a"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"256 char name":     {`{"name":"` + strings.Repeat("x", 256) + `","slug":"a"}`, []apperror.FieldError{fieldErr("name", "max")}},
		"NUL name":          {`{"name":"a\u0000b","slug":"a"}`, []apperror.FieldError{fieldErr("name", "format")}},
		"name wrong type":   {`{"name":123,"slug":"a"}`, []apperror.FieldError{fieldErr("name", "type")}},
		"name object":       {`{"name":{"k":"` + secret + `"},"slug":"a"}`, []apperror.FieldError{fieldErr("name", "type")}},
		"missing slug":      {`{"name":"n"}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"null slug":         {`{"name":"n","slug":null}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"empty slug":        {`{"name":"n","slug":""}`, []apperror.FieldError{fieldErr("slug", "required")}},
		"slug uppercase":    {`{"name":"n","slug":"Abc` + secret + `"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug underscore":   {`{"name":"n","slug":"a_b"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug space":        {`{"name":"n","slug":" a"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"slug unicode":      {`{"name":"n","slug":"café"}`, []apperror.FieldError{fieldErr("slug", "format")}},
		"256 char slug":     {`{"name":"n","slug":"` + strings.Repeat("a", 256) + `"}`, []apperror.FieldError{fieldErr("slug", "max")}},
		"slug wrong type":   {`{"name":"n","slug":true}`, []apperror.FieldError{fieldErr("slug", "type")}},
		"parent not uuid":   {`{"name":"n","slug":"a","parent_id":"` + secret + `"}`, []apperror.FieldError{fieldErr("parent_id", "uuid")}},
		"parent empty":      {`{"name":"n","slug":"a","parent_id":""}`, []apperror.FieldError{fieldErr("parent_id", "uuid")}},
		"parent wrong type": {`{"name":"n","slug":"a","parent_id":42}`, []apperror.FieldError{fieldErr("parent_id", "type")}},
		"parent object":     {`{"name":"n","slug":"a","parent_id":{"k":"` + secret + `"}}`, []apperror.FieldError{fieldErr("parent_id", "type")}},
		"empty object":      {`{}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "required")}},
		"everything wrong":  {`{"name":"","slug":"A","parent_id":"x"}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "format"), fieldErr("parent_id", "uuid")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			got := post(newRouter(repo), tc.body)
			got.requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if repo.writes != 0 || strings.Contains(got.raw, secret) {
				t.Fatalf("writes=%d body=%s", repo.writes, got.raw)
			}
		})
	}
	for name, body := range map[string]string{"empty body": "", "malformed": `{"name":`, "null": "null", "array": `[]`, "string": `"x"`, "two values": `{"name":"n","slug":"a"}{}`} {
		repo := &memoryRepo{}
		post(newRouter(repo), body).requireError(t, 400, "VALIDATION_ERROR")
		if repo.writes != 0 {
			t.Fatalf("%s reached the repository", name)
		}
	}
}

func TestCategoryBodyLimit(t *testing.T) {
	const limit = 1 << 20
	prefix, suffix := `{"name":"n","slug":"big","extra":"`, `"}`
	exact := prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)) + suffix
	if len(exact) != limit {
		t.Fatalf("test body is %d bytes", len(exact))
	}
	if got := post(newRouter(&memoryRepo{}), exact); got.status != 201 {
		t.Fatalf("body of exactly 1 MiB: %d %.200s", got.status, got.raw)
	}
	over := exact[:len(exact)-2] + "x" + suffix
	repo := threeLevels()
	post(newRouter(repo), over).requireError(t, 400, "VALIDATION_ERROR")
	patch(newRouter(repo), idN(1), over).requireError(t, 400, "VALIDATION_ERROR")
	if repo.writes != 0 {
		t.Fatal("oversized body reached the repository")
	}
}

func TestCategoryCreateConflictAndMissingParent(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	post(router, `{"name":"x","slug":"root"}`).requireError(t, 409, "CONFLICT")
	post(router, `{"name":"x","slug":"x","parent_id":"`+unknownID+`"}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("parent_id", "exists"))
	if len(repo.cats) != 4 {
		t.Fatalf("categories=%d", len(repo.cats))
	}
}

func TestCategoryGet(t *testing.T) {
	repo := &memoryRepo{}
	repo.cats = []taxonomy.Category{{
		ID: idN(1), Name: "Name", Slug: "name", ParentID: ptr(idN(2)),
		CreatedAt: time.Date(2026, 1, 2, 10, 4, 5, 0, zone), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}}
	router := newRouter(repo)
	got := get(router, "/"+strings.ToUpper(idN(1)))
	want := `{"data":{"id":"` + idN(1) + `","name":"Name","slug":"name","parent_id":"` + idN(2) + `","sort_order":0,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T03:04:05Z"}}`
	if got.status != 200 || got.raw != want {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	repo.cats[0].ParentID = nil
	if got := get(router, "/"+idN(1)); !strings.Contains(got.raw, `"parent_id":null`) {
		t.Fatalf("root: %s", got.raw)
	}
	get(router, "/"+unknownID).requireError(t, 404, "NOT_FOUND")
	for _, id := range []string{"abc", "123", idN(1) + "0", "title;DROP%20TABLE"} {
		get(router, "/"+id).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
	}
}

func seeded(n int) *memoryRepo {
	repo := &memoryRepo{}
	for i := 1; i <= n; i++ {
		repo.seed(idN(i), fmt.Sprintf("n%02d", i), fmt.Sprintf("s%d", i), nil)
	}
	return repo
}

func TestCategoryListEnvelopeAndOrder(t *testing.T) {
	repo := &memoryRepo{}
	repo.seed(idN(1), "b", "s1", nil)
	repo.seed(idN(2), "a", "s2", nil)
	repo.seed(idN(3), "B", "s3", nil)
	got := get(newRouter(repo), "?per_page=2")
	var body struct {
		Data struct {
			Items      []map[string]any `json:"items"`
			Pagination map[string]int   `json:"pagination"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if got.status != 200 || len(body.Data.Items) != 2 || len(body.Data.Items[0]) != 7 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	// Byte order puts "B" before "a".
	if body.Data.Items[0]["name"] != "B" || body.Data.Items[1]["name"] != "a" {
		t.Fatalf("order: %s", got.raw)
	}
	if want := map[string]int{"page": 1, "per_page": 2, "total": 3, "total_pages": 2}; !reflect.DeepEqual(body.Data.Pagination, want) {
		t.Fatalf("pagination %v", body.Data.Pagination)
	}
	got.requireNoStore(t)
}

func TestCategoryListDefaultsEmptyAndBeyondLastPage(t *testing.T) {
	got := get(newRouter(seeded(45)), "")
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
	empty := get(newRouter(&memoryRepo{}), "")
	if want := `{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}`; empty.status != 200 || empty.raw != want {
		t.Fatalf("empty: %d %s", empty.status, empty.raw)
	}
	beyond := get(newRouter(seeded(5)), "?page=4&per_page=2")
	if want := `{"data":{"items":[],"pagination":{"page":4,"per_page":2,"total":5,"total_pages":3}}}`; beyond.status != 200 || beyond.raw != want {
		t.Fatalf("beyond: %d %s", beyond.status, beyond.raw)
	}
	if got := get(newRouter(seeded(1)), "?per_page=100&page=10000000"); got.status != 200 {
		t.Fatalf("limits: %d %s", got.status, got.raw)
	}
}

func TestCategoryListValidation(t *testing.T) {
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
			repo := seeded(3)
			got := get(newRouter(repo), "?"+tc.query)
			got.requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if repo.reads != 0 {
				t.Fatal("invalid query reached the repository")
			}
		})
	}
	// Unknown parameters are ignored.
	if got := get(newRouter(seeded(1)), "?sort=x&unknown=1"); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestCategoryTree(t *testing.T) {
	repo := threeLevels()
	repo.seed(idN(5), "Alpha", "alpha", ptr(idN(1)))
	got := get(newRouter(repo), "/tree")
	node := func(id, name, slug, parent, children string) string {
		return `{"id":"` + id + `","name":"` + name + `","slug":"` + slug + `","parent_id":` + parent +
			`,"sort_order":0,"created_at":"2026-11-14T12:47:51Z","updated_at":"2026-11-14T12:47:51Z","children":` + children + `}`
	}
	q := func(id string) string { return `"` + id + `"` }
	grand := node(idN(3), "Grandchild", "grandchild", q(idN(2)), "[]")
	child := node(idN(2), "Child", "child", q(idN(1)), "["+grand+"]")
	alpha := node(idN(5), "Alpha", "alpha", q(idN(1)), "[]")
	root := node(idN(1), "Root", "root", "null", "["+alpha+","+child+"]")
	other := node(idN(4), "Other", "other", "null", "[]")
	want := `{"data":[` + other + `,` + root + `]}`
	if got.status != 200 || got.raw != want {
		t.Fatalf("%d\n got %s\nwant %s", got.status, got.raw, want)
	}
	got.requireNoStore(t)
}

func TestCategoryTreeEmptyAndRouteOrder(t *testing.T) {
	got := get(newRouter(&memoryRepo{}), "/tree")
	if got.status != 200 || got.raw != `{"data":[]}` {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	// "tree" is the static route, not an invalid :id.
	repo := threeLevels()
	if got := get(newRouter(repo), "/tree"); got.status != 200 || strings.Contains(got.raw, "VALIDATION") {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestCategoryPatchPartial(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	before := repo.cats[1]
	got := patch(router, strings.ToUpper(idN(2)), `{"id":"ffffffff-ffff-4fff-8fff-ffffffffffff","created_at":"2001-01-01T00:00:00Z","name":"  Renamed "}`)
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	d := body.Data
	if got.status != 200 || d["name"] != "Renamed" || d["slug"] != "child" || d["parent_id"] != idN(1) || d["id"] != idN(2) {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	if d["created_at"] != "2026-11-14T12:47:51Z" || d["updated_at"] == d["created_at"] || !repo.cats[1].UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("timestamps: %v", d)
	}
	got = patch(router, idN(2), `{"slug":"child-new"}`)
	got.decode(t, &body)
	if got.status != 200 || body.Data["slug"] != "child-new" || body.Data["name"] != "Renamed" {
		t.Fatalf("%d %s", got.status, got.raw)
	}
}

func TestCategoryPatchParent(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	got := patch(router, idN(3), `{"parent_id":null}`)
	if got.status != 200 || !strings.Contains(got.raw, `"parent_id":null`) || repo.cats[2].ParentID != nil {
		t.Fatalf("to root: %d %s", got.status, got.raw)
	}
	got = patch(router, idN(3), `{"parent_id":"`+strings.ToUpper(idN(4))+`"}`)
	if got.status != 200 || repo.cats[2].ParentID == nil || *repo.cats[2].ParentID != idN(4) || repo.cats[2].Name != "Grandchild" {
		t.Fatalf("move: %d %s", got.status, got.raw)
	}
}

func TestCategoryPatchValidation(t *testing.T) {
	secret := "SECRET-CLIENT-VALUE"
	for name, tc := range map[string]struct {
		body   string
		fields []apperror.FieldError
	}{
		"empty object":      {`{}`, nil},
		"only unknown keys": {`{"id":"` + idN(2) + `","created_at":"x"}`, nil},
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
		"parent not uuid":   {`{"parent_id":"` + secret + `"}`, []apperror.FieldError{fieldErr("parent_id", "uuid")}},
		"parent wrong type": {`{"parent_id":false}`, []apperror.FieldError{fieldErr("parent_id", "type")}},
		"several":           {`{"name":null,"slug":"A","parent_id":"x"}`, []apperror.FieldError{fieldErr("name", "required")}},
		"service several":   {`{"name":"","slug":"A","parent_id":"x"}`, []apperror.FieldError{fieldErr("name", "required"), fieldErr("slug", "format"), fieldErr("parent_id", "uuid")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := threeLevels()
			before := append([]taxonomy.Category{}, repo.cats...)
			got := patch(newRouter(repo), idN(2), tc.body)
			got.requireError(t, 400, "VALIDATION_ERROR", tc.fields...)
			if strings.Contains(got.raw, secret) || strings.Contains(got.raw, `"details"`) != (len(tc.fields) > 0) {
				t.Fatalf("body: %s", got.raw)
			}
			if repo.writes != 0 || !reflect.DeepEqual(repo.cats, before) {
				t.Fatal("rejected PATCH changed data")
			}
		})
	}
	for _, body := range []string{"", `{"name":`, "null", `[]`} {
		patch(newRouter(threeLevels()), idN(2), body).requireError(t, 400, "VALIDATION_ERROR")
	}
	patch(newRouter(threeLevels()), "nope", `{"name":"n"}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
}

func TestCategoryPatchRejectedParents(t *testing.T) {
	for name, tc := range map[string]struct {
		id, parent string
		status     int
		code       string
		details    []apperror.FieldError
	}{
		"itself":     {idN(1), idN(1), 409, "CONFLICT", nil},
		"child":      {idN(1), idN(2), 409, "CONFLICT", nil},
		"grandchild": {idN(1), idN(3), 409, "CONFLICT", nil},
		"missing":    {idN(1), unknownID, 400, "VALIDATION_ERROR", []apperror.FieldError{fieldErr("parent_id", "exists")}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := threeLevels()
			before := append([]taxonomy.Category{}, repo.cats...)
			got := patch(newRouter(repo), tc.id, `{"parent_id":"`+tc.parent+`"}`)
			got.requireError(t, tc.status, tc.code, tc.details...)
			if !reflect.DeepEqual(repo.cats, before) {
				t.Fatalf("data changed: %+v", repo.cats)
			}
		})
	}
}

func TestCategoryPatchSlugAndNotFound(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	patch(router, idN(2), `{"slug":"root"}`).requireError(t, 409, "CONFLICT")
	if repo.cats[1].Slug != "child" {
		t.Fatal("conflicting PATCH changed the slug")
	}
	if got := patch(router, idN(2), `{"slug":"child"}`); got.status != 200 {
		t.Fatalf("own slug: %d %s", got.status, got.raw)
	}
	patch(router, unknownID, `{"name":"n"}`).requireError(t, 404, "NOT_FOUND")
}

func TestCategoryDelete(t *testing.T) {
	repo := threeLevels()
	router := newRouter(repo)
	del(router, idN(1)).requireError(t, 409, "CONFLICT")
	if len(repo.cats) != 4 {
		t.Fatal("category with children was deleted")
	}
	got := del(router, idN(3))
	if got.status != 204 || got.raw != "" || len(repo.cats) != 3 {
		t.Fatalf("%d %q", got.status, got.raw)
	}
	got.requireNoStore(t)
	del(router, idN(3)).requireError(t, 404, "NOT_FOUND")
	del(router, unknownID).requireError(t, 404, "NOT_FOUND")
	del(router, "nope").requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
}

func TestPresentTreeIsNotRecursive(t *testing.T) {
	const depth = 50_000
	root := &taxonomy.CategoryNode{Category: taxonomy.Category{ID: "0"}, Children: []*taxonomy.CategoryNode{}}
	tail := root
	for i := 1; i < depth; i++ {
		next := &taxonomy.CategoryNode{Category: taxonomy.Category{ID: "n"}, Children: []*taxonomy.CategoryNode{}}
		tail.Children = append(tail.Children, next)
		tail = next
	}
	out := presentTree([]*taxonomy.CategoryNode{root})
	n := 1
	for node := out[0]; len(node.Children) > 0; node = node.Children[0] {
		n++
	}
	if n != depth {
		t.Fatalf("depth=%d want %d", n, depth)
	}
}

func TestCategoryTreeSortOrderInJSON(t *testing.T) {
	repo := threeLevels()
	repo.cats[0].SortOrder = 1 // Root after Other
	got := get(newRouter(repo), "/tree")
	var body struct {
		Data []struct {
			Name      string `json:"name"`
			SortOrder int    `json:"sort_order"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if len(body.Data) != 2 || body.Data[0].Name != "Other" || body.Data[1].Name != "Root" || body.Data[1].SortOrder != 1 {
		t.Fatalf("tree=%s", got.raw)
	}
}

func TestCategoryMove(t *testing.T) {
	move := func(router *gin.Engine, id, body string) reply {
		return do(router, "POST", base+"/"+id+"/move", body, writeHeaders)
	}
	repo := threeLevels()
	got := move(newRouter(repo), idN(4), `{"direction":"down"}`)
	var body struct {
		Data struct {
			ID        string `json:"id"`
			SortOrder int    `json:"sort_order"`
		} `json:"data"`
	}
	got.decode(t, &body)
	if got.status != 200 || body.Data.ID != idN(4) || body.Data.SortOrder != 1 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	got.requireNoStore(t)
	move(newRouter(threeLevels()), idN(4), `{}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("direction", "format"))
	move(newRouter(threeLevels()), idN(4), `{"direction":"left"}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("direction", "format"))
	move(newRouter(threeLevels()), idN(4), `{"direction":1}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("direction", "type"))
	move(newRouter(threeLevels()), "nope", `{"direction":"up"}`).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
	move(newRouter(threeLevels()), "00000000-0000-4000-8000-0000000000ff", `{"direction":"up"}`).requireError(t, 404, "NOT_FOUND")
}
