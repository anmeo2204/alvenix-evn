package app

import (
	"context"
	"encoding/json"
	"fmt"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/modules/taxonomy/taxonomyhttp"

	"github.com/gin-gonic/gin"
)

const (
	tagBase       = "/api/v1/tags"
	tagGoID       = "00000000-0000-4000-8000-000000000001"
	tagRustID     = "00000000-0000-4000-8000-000000000002"
	tagUnknownID  = "99999999-9999-4999-8999-999999999999"
	tagMalformed  = "not-a-uuid"
	tagCreateBody = `{"name":"Zig","slug":"zig"}`
	tagPatchBody  = `{"name":"Changed"}`
)

// tagRepo is a minimal in-memory taxonomy.Repository for the tag methods; the
// embedded nil interface makes any other call panic.
type tagRepo struct {
	taxonomy.Repository
	tags   []taxonomy.Tag
	err    error
	writes int // Create, Update and Delete calls that reached the repository
}

// newTagRepo holds Go(1) and Rust(2).
func newTagRepo() *tagRepo {
	at := time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	return &tagRepo{tags: []taxonomy.Tag{
		{ID: tagGoID, Name: "Go", Slug: "go", CreatedAt: at, UpdatedAt: at},
		{ID: tagRustID, Name: "Rust", Slug: "rust", CreatedAt: at, UpdatedAt: at},
	}}
}

func (r *tagRepo) find(id string) int {
	for i, t := range r.tags {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (r *tagRepo) CreateTag(_ context.Context, t taxonomy.Tag) (taxonomy.Tag, error) {
	r.writes++
	if r.err != nil {
		return taxonomy.Tag{}, r.err
	}
	for _, other := range r.tags {
		if other.Slug == t.Slug {
			return taxonomy.Tag{}, taxonomy.ErrTagSlugTaken
		}
	}
	t.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.tags)+1)
	t.CreatedAt = time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	t.UpdatedAt = t.CreatedAt
	r.tags = append(r.tags, t)
	return t, nil
}

func (r *tagRepo) TagByID(_ context.Context, id string) (taxonomy.Tag, error) {
	if r.err != nil {
		return taxonomy.Tag{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.tags[i], nil
	}
	return taxonomy.Tag{}, taxonomy.ErrTagNotFound
}

func (r *tagRepo) ListTags(_ context.Context, limit, offset int) ([]taxonomy.Tag, int, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	all := slices.Clone(r.tags)
	sort.Slice(all, func(i, j int) bool {
		return all[i].Name < all[j].Name || all[i].Name == all[j].Name && all[i].ID < all[j].ID
	})
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *tagRepo) UpdateTag(_ context.Context, id string, u taxonomy.TagUpdate) (taxonomy.Tag, error) {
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
	if u.Name != nil {
		r.tags[i].Name = *u.Name
	}
	if u.Slug != nil {
		r.tags[i].Slug = *u.Slug
	}
	r.tags[i].UpdatedAt = r.tags[i].UpdatedAt.Add(time.Hour)
	return r.tags[i], nil
}

func (r *tagRepo) DeleteTag(_ context.Context, id string) error {
	r.writes++
	if r.err != nil {
		return r.err
	}
	i := r.find(id)
	if i < 0 {
		return taxonomy.ErrTagNotFound
	}
	r.tags = slices.Delete(r.tags, i, i+1)
	return nil
}

// tagFixture is a logged-in user holding the given roles over the real router,
// the real identityhttp middleware, the real rbac.AuthorizationService on a
// fake checker and an in-memory tag repository.
type tagFixture struct {
	router  *gin.Engine
	repo    *tagRepo
	checker *catChecker
	cookie  *http.Cookie
	token   string
}

func newTagFixture(t *testing.T, roles ...authTestRole) tagFixture {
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
	auth := identityhttp.New(identity.NewService(identityRepo, 24*time.Hour), authTestOrigin, false, nil)
	repo := newTagRepo()
	checker := &catChecker{roles: roles}
	tags := taxonomyhttp.NewTagHandler(taxonomy.NewTagService(repo), auth.Auth(), auth.CSRF(), rbac.NewAuthorizationService(checker))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, nil, tags)
	f := tagFixture{router: router, repo: repo, checker: checker}
	// Logging in asks no permission; the counter starts at zero after it.
	f.cookie, f.token = authTestFixture{router: router}.login(t)
	return f
}

func newTagAdminFixture(t *testing.T) tagFixture {
	t.Helper()
	return newTagFixture(t, authTestSystemRole(t, rbactest.Admin))
}

// send sends a request with the given cookie and headers; empty header values
// are omitted.
func (f tagFixture) send(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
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

// as sends the request as the logged-in user. Writes carry the valid CSRF
// token and Origin.
func (f tagFixture) as(method, path, body string) *httptest.ResponseRecorder {
	headers := map[string]string{}
	if method != http.MethodGet {
		headers = map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json"}
	}
	return f.send(method, path, body, f.cookie, headers)
}

// tagRoute is one of the five tag routes.
type tagRoute struct {
	name, method, path, body string
	perm                     rbac.Permission
	ok                       int
}

func (r tagRoute) write() bool { return r.method != http.MethodGet }

func (r tagRoute) at(id string) string { return strings.ReplaceAll(r.path, "{id}", id) }

// call sends the route as the logged-in user, using id in place of {id}.
func (f tagFixture) call(r tagRoute, id string) *httptest.ResponseRecorder {
	return f.as(r.method, r.at(id), r.body)
}

var tagRoutes = []tagRoute{
	{"GET list", http.MethodGet, tagBase, "", rbac.TagsRead, http.StatusOK},
	{"GET by id", http.MethodGet, tagBase + "/{id}", "", rbac.TagsRead, http.StatusOK},
	{"POST", http.MethodPost, tagBase, tagCreateBody, rbac.TagsCreate, http.StatusCreated},
	{"PATCH", http.MethodPatch, tagBase + "/{id}", tagPatchBody, rbac.TagsUpdate, http.StatusOK},
	{"DELETE", http.MethodDelete, tagBase + "/{id}", "", rbac.TagsDelete, http.StatusNoContent},
}

// requireTagError checks status, the error envelope with request_id and the
// no-store header.
func requireTagError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	requireAuthTestError(t, response, status, code)
	requireAuthTestNoStore(t, response)
	var body struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.RequestID == "" {
		t.Fatalf("%d without request_id: %s", status, response.Body.String())
	}
}

// requireTagsUnchanged checks that nothing was written and the seeded rows are
// as they were.
func requireTagsUnchanged(t *testing.T, f tagFixture) {
	t.Helper()
	want := newTagRepo().tags
	if f.repo.writes != 0 || !reflect.DeepEqual(f.repo.tags, want) {
		t.Fatalf("tags changed: writes=%d tags=%+v", f.repo.writes, f.repo.tags)
	}
}

func requireTagAuthorizerNotAsked(t *testing.T, f tagFixture) {
	t.Helper()
	if f.checker.calls != 0 {
		t.Fatalf("permission checker was asked %d time(s) before the request passed CSRF", f.checker.calls)
	}
}

func TestTagUnauthenticated(t *testing.T) {
	f := newTagAdminFixture(t)
	for _, r := range tagRoutes {
		t.Run(r.name, func(t *testing.T) {
			// A valid CSRF token and Origin do not replace the session.
			response := f.send(r.method, r.at(tagRustID), r.body, nil, map[string]string{
				"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json",
			})
			requireTagError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
	requireTagAuthorizerNotAsked(t, f)
	requireTagsUnchanged(t, f)
}

func TestTagWriteCSRFRejections(t *testing.T) {
	f := newTagAdminFixture(t)
	for _, r := range tagRoutes {
		if !r.write() {
			continue
		}
		for _, tc := range []struct {
			name    string
			headers map[string]string
		}{
			{"missing X-CSRF-Token", map[string]string{"Origin": authTestOrigin}},
			{"wrong X-CSRF-Token", map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": "wrong-" + f.token}},
			{"foreign Origin", map[string]string{"Origin": "https://evil.example.test", "X-CSRF-Token": f.token}},
			{"no Origin and no Referer", map[string]string{"X-CSRF-Token": f.token}},
		} {
			t.Run(r.name+" "+tc.name, func(t *testing.T) {
				tc.headers["Content-Type"] = "application/json"
				response := f.send(r.method, r.at(tagRustID), r.body, f.cookie, tc.headers)
				requireTagError(t, response, http.StatusForbidden, "FORBIDDEN")
			})
		}
	}
	requireTagAuthorizerNotAsked(t, f)
	requireTagsUnchanged(t, f)
}

func TestTagAdminJourney(t *testing.T) {
	f := newTagAdminFixture(t)
	type tag struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	var created tag
	response := f.as(http.MethodPost, tagBase, `{"name":" Zig ","slug":"zig","parent_id":"`+tagGoID+`"}`)
	requireAuthTestStatus(t, response, http.StatusCreated)
	requireAuthTestNoStore(t, response)
	decodeAuthTestData(t, response, &created)
	if created.ID == "" || created.Name != "Zig" || created.Slug != "zig" {
		t.Fatalf("created=%+v", created)
	}

	response = f.as(http.MethodGet, tagBase, "")
	requireAuthTestStatus(t, response, http.StatusOK)
	var list struct {
		Items      []tag `json:"items"`
		Pagination struct {
			Total      int `json:"total"`
			TotalPages int `json:"total_pages"`
		} `json:"pagination"`
	}
	decodeAuthTestData(t, response, &list)
	if len(list.Items) != 3 || list.Items[0].ID != tagGoID || list.Items[2].ID != created.ID || list.Pagination.Total != 3 || list.Pagination.TotalPages != 1 {
		t.Fatalf("list=%s", response.Body.String())
	}

	response = f.as(http.MethodPatch, tagBase+"/"+created.ID, `{"slug":"zig-lang"}`)
	requireAuthTestStatus(t, response, http.StatusOK)
	// A slug of another tag conflicts; the tag's own slug does not.
	requireTagError(t, f.as(http.MethodPatch, tagBase+"/"+created.ID, `{"slug":"go"}`), http.StatusConflict, "CONFLICT")
	requireAuthTestStatus(t, f.as(http.MethodPatch, tagBase+"/"+created.ID, `{"slug":"zig-lang"}`), http.StatusOK)

	response = f.as(http.MethodDelete, tagBase+"/"+created.ID, "")
	requireAuthTestStatus(t, response, http.StatusNoContent)
	requireAuthTestNoStore(t, response)
	if response.Body.Len() != 0 {
		t.Fatalf("204 with body %q", response.Body.String())
	}
	requireTagError(t, f.as(http.MethodDelete, tagBase+"/"+created.ID, ""), http.StatusNotFound, "NOT_FOUND")
	requireTagError(t, f.as(http.MethodGet, tagBase+"/"+created.ID, ""), http.StatusNotFound, "NOT_FOUND")
	requireTagError(t, f.as(http.MethodGet, tagBase+"/"+tagMalformed, ""), http.StatusBadRequest, "VALIDATION_ERROR")
	requireTagError(t, f.as(http.MethodPost, tagBase, `{"name":"x","slug":"go"}`), http.StatusConflict, "CONFLICT")
}

// TestTagNoStoreAndRequestIDOnEveryStatus covers 200, 201, 204, 400, 401, 403,
// 404, 409 and 500 of the five routes.
func TestTagNoStoreAndRequestIDOnEveryStatus(t *testing.T) {
	f := newTagAdminFixture(t)
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"400 body", http.MethodPost, tagBase, `{}`, 400, "VALIDATION_ERROR"},
		{"400 json", http.MethodPost, tagBase, `{`, 400, "VALIDATION_ERROR"},
		{"400 null root", http.MethodPost, tagBase, `null`, 400, "VALIDATION_ERROR"},
		{"400 id", http.MethodGet, tagBase + "/" + tagMalformed, "", 400, "VALIDATION_ERROR"},
		{"400 page", http.MethodGet, tagBase + "?page=0", "", 400, "VALIDATION_ERROR"},
		{"400 empty patch", http.MethodPatch, tagBase + "/" + tagRustID, `{}`, 400, "VALIDATION_ERROR"},
		{"404 get", http.MethodGet, tagBase + "/" + tagUnknownID, "", 404, "NOT_FOUND"},
		{"404 patch", http.MethodPatch, tagBase + "/" + tagUnknownID, tagPatchBody, 404, "NOT_FOUND"},
		{"404 delete", http.MethodDelete, tagBase + "/" + tagUnknownID, "", 404, "NOT_FOUND"},
		{"409 post", http.MethodPost, tagBase, `{"name":"x","slug":"go"}`, 409, "CONFLICT"},
		{"409 patch", http.MethodPatch, tagBase + "/" + tagRustID, `{"slug":"go"}`, 409, "CONFLICT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireTagError(t, f.as(tc.method, tc.path, tc.body), tc.status, tc.code)
		})
	}
	// Only the two 404 writes and the two slug conflicts reached the
	// repository; none changed it.
	if f.repo.writes != 4 {
		t.Fatalf("writes=%d want 4", f.repo.writes)
	}
	if !reflect.DeepEqual(f.repo.tags, newTagRepo().tags) {
		t.Fatalf("tags changed: %+v", f.repo.tags)
	}

	// 500 from the repository: no detail in the body.
	f.repo.err = fmt.Errorf("connection to 10.0.0.1 refused")
	for _, r := range tagRoutes {
		response := f.call(r, tagRustID)
		requireTagError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
		if strings.Contains(response.Body.String(), "10.0.0.1") {
			t.Fatalf("%s leaked detail: %s", r.name, response.Body.String())
		}
	}
}
