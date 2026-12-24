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
	catBase       = "/api/v1/categories"
	catRootID     = "00000000-0000-4000-8000-000000000001"
	catChildID    = "00000000-0000-4000-8000-000000000002"
	catUnknownID  = "99999999-9999-4999-8999-999999999999"
	catMalformed  = "not-a-uuid"
	catCreateBody = `{"name":"Second","slug":"second"}`
	catPatchBody  = `{"name":"Changed"}`
)

// catRepo is a minimal in-memory taxonomy.Repository for the category methods;
// the embedded nil interface makes any other call panic.
type catRepo struct {
	taxonomy.Repository
	cats   []taxonomy.Category
	err    error
	writes int // Create, Update and Delete calls that reached the repository
}

// newCatRepo holds Root(1) and its child Child(2).
func newCatRepo() *catRepo {
	at := time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	root, child := catRootID, catChildID
	return &catRepo{cats: []taxonomy.Category{
		{ID: root, Name: "Root", Slug: "root", CreatedAt: at, UpdatedAt: at},
		{ID: child, Name: "Child", Slug: "child", ParentID: &root, CreatedAt: at, UpdatedAt: at},
	}}
}

func (r *catRepo) find(id string) int {
	for i, c := range r.cats {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func (r *catRepo) CreateCategory(_ context.Context, c taxonomy.Category) (taxonomy.Category, error) {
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
	c.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.cats)+1)
	c.CreatedAt = time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	c.UpdatedAt = c.CreatedAt
	r.cats = append(r.cats, c)
	return c, nil
}

func (r *catRepo) CategoryByID(_ context.Context, id string) (taxonomy.Category, error) {
	if r.err != nil {
		return taxonomy.Category{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.cats[i], nil
	}
	return taxonomy.Category{}, taxonomy.ErrCategoryNotFound
}

func (r *catRepo) sorted() []taxonomy.Category {
	out := slices.Clone(r.cats)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name || out[i].Name == out[j].Name && out[i].ID < out[j].ID
	})
	return out
}

func (r *catRepo) ListCategories(_ context.Context, limit, offset int) ([]taxonomy.Category, int, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	all := r.sorted()
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *catRepo) AllCategories(context.Context) ([]taxonomy.Category, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.sorted(), nil
}

func (r *catRepo) UpdateCategory(_ context.Context, id string, u taxonomy.CategoryUpdate) (taxonomy.Category, error) {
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
		// The new parent must not be the category or one of its descendants.
		for cur := u.Parent.ID; cur != nil; cur = r.cats[r.find(*cur)].ParentID {
			if *cur == id {
				return taxonomy.Category{}, taxonomy.ErrCycle
			}
		}
	}
	if u.Name != nil {
		r.cats[i].Name = *u.Name
	}
	if u.Slug != nil {
		r.cats[i].Slug = *u.Slug
	}
	if u.Parent.Set {
		r.cats[i].ParentID = u.Parent.ID
	}
	r.cats[i].UpdatedAt = r.cats[i].UpdatedAt.Add(time.Hour)
	return r.cats[i], nil
}

func (r *catRepo) DeleteCategory(_ context.Context, id string) error {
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
	r.cats = slices.Delete(r.cats, i, i+1)
	return nil
}

// catChecker is a fake rbac.PermissionChecker: the fixture user holds exactly
// the listed roles and the permission is the union over those roles. A set err
// is returned for every question.
type catChecker struct {
	roles []authTestRole
	calls int
	err   error
}

func (c *catChecker) UserHasPermission(_ context.Context, userID string, name rbac.Permission) (bool, error) {
	c.calls++
	if c.err != nil {
		return false, c.err
	}
	if userID != "test-user" {
		return false, nil
	}
	for _, role := range c.roles {
		if slices.Contains(role.Permissions, name) {
			return true, nil
		}
	}
	return false, nil
}

// catFixture is a logged-in user holding the given roles over the real router,
// the real identityhttp middleware, the real rbac.AuthorizationService on a
// fake checker and an in-memory category repository.
type catFixture struct {
	router  *gin.Engine
	repo    *catRepo
	checker *catChecker
	cookie  *http.Cookie
	token   string
}

func newCatFixture(t *testing.T, roles ...authTestRole) catFixture {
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
	repo := newCatRepo()
	checker := &catChecker{roles: roles}
	categories := taxonomyhttp.NewCategoryHandler(taxonomy.NewCategoryService(repo), auth.Auth(), auth.CSRF(), rbac.NewAuthorizationService(checker))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, nil, categories)
	f := catFixture{router: router, repo: repo, checker: checker}
	// Logging in asks no permission; the counter starts at zero after it.
	f.cookie, f.token = authTestFixture{router: router}.login(t)
	return f
}

func newCatAdminFixture(t *testing.T) catFixture {
	t.Helper()
	return newCatFixture(t, authTestSystemRole(t, rbactest.Admin))
}

// send sends a request with the given cookie and headers; empty header values
// are omitted.
func (f catFixture) send(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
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
func (f catFixture) as(method, path, body string) *httptest.ResponseRecorder {
	headers := map[string]string{}
	if method != http.MethodGet {
		headers = map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json"}
	}
	return f.send(method, path, body, f.cookie, headers)
}

// catRoute is one of the six category routes.
type catRoute struct {
	name, method, path, body string
	perm                     rbac.Permission
	ok                       int
}

func (r catRoute) write() bool { return r.method != http.MethodGet }

func (r catRoute) at(id string) string { return strings.ReplaceAll(r.path, "{id}", id) }

var catRoutes = []catRoute{
	{"GET list", http.MethodGet, catBase, "", rbac.CategoriesRead, http.StatusOK},
	{"GET tree", http.MethodGet, catBase + "/tree", "", rbac.CategoriesRead, http.StatusOK},
	{"GET by id", http.MethodGet, catBase + "/{id}", "", rbac.CategoriesRead, http.StatusOK},
	{"POST", http.MethodPost, catBase, catCreateBody, rbac.CategoriesCreate, http.StatusCreated},
	{"PATCH", http.MethodPatch, catBase + "/{id}", catPatchBody, rbac.CategoriesUpdate, http.StatusOK},
	{"DELETE", http.MethodDelete, catBase + "/{id}", "", rbac.CategoriesDelete, http.StatusNoContent},
}

// requireCatError checks status, the error envelope with request_id and the
// no-store header.
func requireCatError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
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

// requireCatsUnchanged checks that nothing was written and the seeded rows are
// as they were.
func requireCatsUnchanged(t *testing.T, f catFixture) {
	t.Helper()
	want := newCatRepo().cats
	if f.repo.writes != 0 || !reflect.DeepEqual(f.repo.cats, want) {
		t.Fatalf("categories changed: writes=%d cats=%+v", f.repo.writes, f.repo.cats)
	}
}

func requireCatAuthorizerNotAsked(t *testing.T, f catFixture) {
	t.Helper()
	if f.checker.calls != 0 {
		t.Fatalf("permission checker was asked %d time(s) before the request passed CSRF", f.checker.calls)
	}
}

func TestCategoryUnauthenticated(t *testing.T) {
	f := newCatAdminFixture(t)
	for _, r := range catRoutes {
		t.Run(r.name, func(t *testing.T) {
			// A valid CSRF token and Origin do not replace the session.
			response := f.send(r.method, r.at(catChildID), r.body, nil, map[string]string{
				"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json",
			})
			requireCatError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
	requireCatAuthorizerNotAsked(t, f)
	requireCatsUnchanged(t, f)
}

func TestCategoryWriteCSRFRejections(t *testing.T) {
	f := newCatAdminFixture(t)
	for _, r := range catRoutes {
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
				response := f.send(r.method, r.at(catChildID), r.body, f.cookie, tc.headers)
				requireCatError(t, response, http.StatusForbidden, "FORBIDDEN")
			})
		}
	}
	requireCatAuthorizerNotAsked(t, f)
	requireCatsUnchanged(t, f)
}

func TestCategoryAdminJourney(t *testing.T) {
	f := newCatAdminFixture(t)
	type cat struct {
		ID       string  `json:"id"`
		Name     string  `json:"name"`
		Slug     string  `json:"slug"`
		ParentID *string `json:"parent_id"`
	}
	var created cat
	response := f.as(http.MethodPost, catBase, `{"name":" Second ","slug":"second","parent_id":"`+catChildID+`"}`)
	requireAuthTestStatus(t, response, http.StatusCreated)
	requireAuthTestNoStore(t, response)
	decodeAuthTestData(t, response, &created)
	if created.ID == "" || created.Name != "Second" || created.ParentID == nil || *created.ParentID != catChildID {
		t.Fatalf("created=%+v", created)
	}

	// The three-level chain Root > Child > Second comes back as a tree.
	response = f.as(http.MethodGet, catBase+"/tree", "")
	requireAuthTestStatus(t, response, http.StatusOK)
	var tree []struct {
		cat
		Children []struct {
			cat
			Children []struct {
				cat
				Children []any `json:"children"`
			} `json:"children"`
		} `json:"children"`
	}
	decodeAuthTestData(t, response, &tree)
	if len(tree) != 1 || tree[0].ID != catRootID || len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 ||
		tree[0].Children[0].Children[0].ID != created.ID || tree[0].Children[0].Children[0].Children == nil {
		t.Fatalf("tree=%s", response.Body.String())
	}

	// A parent below the category itself is a conflict; nothing changes.
	response = f.as(http.MethodPatch, catBase+"/"+catRootID, `{"parent_id":"`+created.ID+`"}`)
	requireCatError(t, response, http.StatusConflict, "CONFLICT")
	response = f.as(http.MethodPatch, catBase+"/"+catRootID, `{"parent_id":"`+catUnknownID+`"}`)
	requireCatError(t, response, http.StatusBadRequest, "VALIDATION_ERROR")

	response = f.as(http.MethodDelete, catBase+"/"+catChildID, "")
	requireCatError(t, response, http.StatusConflict, "CONFLICT")
	for _, id := range []string{created.ID, catChildID} {
		response = f.as(http.MethodDelete, catBase+"/"+id, "")
		requireAuthTestStatus(t, response, http.StatusNoContent)
		requireAuthTestNoStore(t, response)
		if response.Body.Len() != 0 {
			t.Fatalf("204 with body %q", response.Body.String())
		}
	}
	requireCatError(t, f.as(http.MethodDelete, catBase+"/"+catChildID, ""), http.StatusNotFound, "NOT_FOUND")
	requireCatError(t, f.as(http.MethodGet, catBase+"/"+catChildID, ""), http.StatusNotFound, "NOT_FOUND")
	requireCatError(t, f.as(http.MethodGet, catBase+"/"+catMalformed, ""), http.StatusBadRequest, "VALIDATION_ERROR")
	requireCatError(t, f.as(http.MethodPost, catBase, `{"name":"x","slug":"root"}`), http.StatusConflict, "CONFLICT")
}

// TestCategoryNoStoreAndRequestIDOnEveryStatus covers 200, 201, 204, 400, 401,
// 403, 404, 409 and 500 of the six routes.
func TestCategoryNoStoreAndRequestIDOnEveryStatus(t *testing.T) {
	f := newCatAdminFixture(t)
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"400 body", http.MethodPost, catBase, `{}`, 400, "VALIDATION_ERROR"},
		{"400 json", http.MethodPost, catBase, `{`, 400, "VALIDATION_ERROR"},
		{"400 id", http.MethodGet, catBase + "/" + catMalformed, "", 400, "VALIDATION_ERROR"},
		{"400 page", http.MethodGet, catBase + "?page=0", "", 400, "VALIDATION_ERROR"},
		{"400 empty patch", http.MethodPatch, catBase + "/" + catChildID, `{}`, 400, "VALIDATION_ERROR"},
		{"404 get", http.MethodGet, catBase + "/" + catUnknownID, "", 404, "NOT_FOUND"},
		{"404 patch", http.MethodPatch, catBase + "/" + catUnknownID, catPatchBody, 404, "NOT_FOUND"},
		{"404 delete", http.MethodDelete, catBase + "/" + catUnknownID, "", 404, "NOT_FOUND"},
		{"409 slug", http.MethodPost, catBase, `{"name":"x","slug":"root"}`, 409, "CONFLICT"},
		{"409 children", http.MethodDelete, catBase + "/" + catRootID, "", 409, "CONFLICT"},
		{"409 cycle", http.MethodPatch, catBase + "/" + catRootID, `{"parent_id":"` + catChildID + `"}`, 409, "CONFLICT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireCatError(t, f.as(tc.method, tc.path, tc.body), tc.status, tc.code)
		})
	}
	// Only the two 404 writes, the slug conflict, the children conflict and the
	// cycle reached the repository; none changed it.
	if f.repo.writes != 5 {
		t.Fatalf("writes=%d want 5", f.repo.writes)
	}
	if !reflect.DeepEqual(f.repo.cats, newCatRepo().cats) {
		t.Fatalf("categories changed: %+v", f.repo.cats)
	}

	// 500 from the repository: no detail in the body.
	f.repo.err = fmt.Errorf("connection to 10.0.0.1 refused")
	for _, r := range catRoutes {
		response := f.as(r.method, r.at(catChildID), r.body)
		requireCatError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
		if strings.Contains(response.Body.String(), "10.0.0.1") {
			t.Fatalf("%s leaked detail: %s", r.name, response.Body.String())
		}
	}
}
