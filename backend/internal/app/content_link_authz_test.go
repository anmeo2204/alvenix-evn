package app

import (
	"context"
	"encoding/json"
	"errors"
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

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/modules/taxonomy/taxonomyhttp"

	"github.com/gin-gonic/gin"
)

const (
	linkContentID  = "00000000-0000-4000-8000-000000000001"
	linkCategoryA  = "00000000-0000-4000-8000-0000000000a1"
	linkCategoryB  = "00000000-0000-4000-8000-0000000000a2"
	linkTagA       = "00000000-0000-4000-8000-0000000000b1"
	linkTagB       = "00000000-0000-4000-8000-0000000000b2"
	linkUnknownID  = "99999999-9999-4999-8999-999999999999"
	linkMalformed  = "not-a-uuid"
	linkCategories = "categories"
	linkTags       = "tags"
)

// contentLinkRepo is a minimal in-memory taxonomy.Repository for the four
// content-link methods; the embedded nil interface makes any other call panic.
// It follows the contract: the content is checked first and an unknown
// reference fails the whole replace.
type contentLinkRepo struct {
	taxonomy.Repository
	live     map[string]bool
	cats     map[string]taxonomy.Category
	tags     map[string]taxonomy.Tag
	catLinks map[string][]string
	tagLinks map[string][]string
	err      error
	calls    int // every method that reached the repository
	writes   int // Replace calls that reached the repository
}

func newContentLinkRepo() *contentLinkRepo {
	at := time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	return &contentLinkRepo{
		live: map[string]bool{linkContentID: true},
		cats: map[string]taxonomy.Category{
			linkCategoryA: {ID: linkCategoryA, Name: "Alpha", Slug: "alpha", CreatedAt: at, UpdatedAt: at},
			linkCategoryB: {ID: linkCategoryB, Name: "Beta", Slug: "beta", CreatedAt: at, UpdatedAt: at},
		},
		tags: map[string]taxonomy.Tag{
			linkTagA: {ID: linkTagA, Name: "Alpha", Slug: "alpha", CreatedAt: at, UpdatedAt: at},
			linkTagB: {ID: linkTagB, Name: "Beta", Slug: "beta", CreatedAt: at, UpdatedAt: at},
		},
		catLinks: map[string][]string{linkContentID: {linkCategoryA}},
		tagLinks: map[string][]string{linkContentID: {linkTagA}},
	}
}

func (r *contentLinkRepo) catsOf(content string) []taxonomy.Category {
	var out []taxonomy.Category
	for _, id := range r.catLinks[content] {
		out = append(out, r.cats[id])
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name || out[i].Name == out[j].Name && out[i].ID < out[j].ID
	})
	return out
}

func (r *contentLinkRepo) tagsOf(content string) []taxonomy.Tag {
	var out []taxonomy.Tag
	for _, id := range r.tagLinks[content] {
		out = append(out, r.tags[id])
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name || out[i].Name == out[j].Name && out[i].ID < out[j].ID
	})
	return out
}

func (r *contentLinkRepo) CategoriesOfContent(_ context.Context, id string) ([]taxonomy.Category, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	return r.catsOf(id), nil
}

func (r *contentLinkRepo) TagsOfContent(_ context.Context, id string) ([]taxonomy.Tag, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	return r.tagsOf(id), nil
}

func (r *contentLinkRepo) ReplaceContentCategories(_ context.Context, id string, ids []string) ([]taxonomy.Category, error) {
	r.calls++
	r.writes++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	for _, ref := range ids {
		if _, ok := r.cats[ref]; !ok {
			return nil, taxonomy.ErrCategoryRefNotFound
		}
	}
	r.catLinks[id] = slices.Clone(ids)
	return r.catsOf(id), nil
}

func (r *contentLinkRepo) ReplaceContentTags(_ context.Context, id string, ids []string) ([]taxonomy.Tag, error) {
	r.calls++
	r.writes++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	for _, ref := range ids {
		if _, ok := r.tags[ref]; !ok {
			return nil, taxonomy.ErrTagRefNotFound
		}
	}
	r.tagLinks[id] = slices.Clone(ids)
	return r.tagsOf(id), nil
}

// linkFixture is a logged-in user holding the given roles over the real router,
// the real identityhttp middleware, the real rbac.AuthorizationService on a
// fake checker, the real Content handler and the content-link handler, so
// both registrars share /contents/:id.
type linkFixture struct {
	router  *gin.Engine
	repo    *contentLinkRepo
	checker *catChecker
	cookie  *http.Cookie
	token   string
}

func newLinkFixture(t *testing.T, roles ...authTestRole) linkFixture {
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
	contentRepo := &authTestContentRepo{}
	if _, err := contentRepo.Create(context.Background(), content.Content{Title: "Hello", Slug: "hello", Status: content.StatusDraft}); err != nil {
		t.Fatal(err)
	}
	repo := newContentLinkRepo()
	checker := &catChecker{roles: roles}
	authz := rbac.NewAuthorizationService(checker)
	contents := contenthttp.New(content.NewService(contentRepo), auth.Auth(), auth.CSRF(), authz)
	links := taxonomyhttp.NewContentLinkHandler(taxonomy.NewContentLinkService(repo), auth.Auth(), auth.CSRF(), authz)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, contents, links)
	f := linkFixture{router: router, repo: repo, checker: checker}
	// Logging in asks no permission; the counter starts at zero after it.
	f.cookie, f.token = authTestFixture{router: router}.login(t)
	return f
}

func newLinkAdminFixture(t *testing.T) linkFixture {
	t.Helper()
	return newLinkFixture(t, authTestSystemRole(t, rbactest.Admin))
}

func (f linkFixture) send(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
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
func (f linkFixture) as(method, path, body string) *httptest.ResponseRecorder {
	headers := map[string]string{}
	if method != http.MethodGet {
		headers = map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json"}
	}
	return f.send(method, path, body, f.cookie, headers)
}

// linkRoute is one of the four content-link routes.
type linkRoute struct {
	name, method, kind string
	perm               rbac.Permission
}

func (r linkRoute) write() bool { return r.method != http.MethodGet }

func (r linkRoute) at(id string) string { return "/api/v1/contents/" + id + "/" + r.kind }

// body is a valid PUT body that replaces the set with the B row.
func (r linkRoute) body() string {
	if !r.write() {
		return ""
	}
	if r.kind == linkCategories {
		return `{"categories":["` + linkCategoryB + `"]}`
	}
	return `{"tags":["` + linkTagB + `"]}`
}

func (f linkFixture) call(r linkRoute, id string) *httptest.ResponseRecorder {
	return f.as(r.method, r.at(id), r.body())
}

var linkRoutes = []linkRoute{
	{"GET categories", http.MethodGet, linkCategories, rbac.ContentRead},
	{"PUT categories", http.MethodPut, linkCategories, rbac.ContentUpdate},
	{"GET tags", http.MethodGet, linkTags, rbac.ContentRead},
	{"PUT tags", http.MethodPut, linkTags, rbac.ContentUpdate},
}

// requireLinkRouteError checks status, the error envelope with request_id and
// the no-store header.
func requireLinkRouteError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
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

// requireLinksUnchanged checks that no PUT reached the repository and the seeded
// links are as they were.
func requireLinksUnchanged(t *testing.T, f linkFixture) {
	t.Helper()
	want := newContentLinkRepo()
	if f.repo.writes != 0 || !reflect.DeepEqual(f.repo.catLinks, want.catLinks) || !reflect.DeepEqual(f.repo.tagLinks, want.tagLinks) {
		t.Fatalf("links changed: writes=%d categories=%v tags=%v", f.repo.writes, f.repo.catLinks, f.repo.tagLinks)
	}
}

func requireLinkIDs(t *testing.T, response *httptest.ResponseRecorder, want ...string) {
	t.Helper()
	var items []struct {
		ID string `json:"id"`
	}
	decodeAuthTestData(t, response, &items)
	got := []string{}
	for _, item := range items {
		got = append(got, item.ID)
	}
	if want == nil {
		want = []string{}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ids=%v want %v (%s)", got, want, response.Body.String())
	}
}

func TestContentLinkUnauthenticated(t *testing.T) {
	f := newLinkAdminFixture(t)
	for _, r := range linkRoutes {
		t.Run(r.name, func(t *testing.T) {
			// A valid CSRF token and Origin do not replace the session.
			response := f.send(r.method, r.at(linkContentID), r.body(), nil, map[string]string{
				"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json",
			})
			requireLinkRouteError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
	if f.checker.calls != 0 || f.repo.calls != 0 {
		t.Fatalf("unauthenticated request got further: checker=%d repo=%d", f.checker.calls, f.repo.calls)
	}
}

func TestContentLinkWriteCSRFRejections(t *testing.T) {
	f := newLinkAdminFixture(t)
	for _, r := range linkRoutes {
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
				response := f.send(r.method, r.at(linkContentID), r.body(), f.cookie, tc.headers)
				requireLinkRouteError(t, response, http.StatusForbidden, "FORBIDDEN")
			})
		}
	}
	if f.checker.calls != 0 || f.repo.calls != 0 {
		t.Fatalf("CSRF rejection got further: checker=%d repo=%d", f.checker.calls, f.repo.calls)
	}
	requireLinksUnchanged(t, f)
}

// TestContentLinkSystemRoleMatrix uses the real rbac.SystemRoles mapping
// through the fake checker. Expected status per route in linkRoutes order.
func TestContentLinkSystemRoleMatrix(t *testing.T) {
	const f = http.StatusForbidden
	for _, tc := range []struct {
		role string
		want [4]int
	}{
		{rbactest.Admin, [4]int{200, 200, 200, 200}},
		{rbactest.Editor, [4]int{200, 200, 200, 200}},
		{rbactest.Viewer, [4]int{200, f, 200, f}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			for i, r := range linkRoutes {
				s := newLinkFixture(t, authTestSystemRole(t, tc.role))
				response := s.call(r, linkContentID)
				requireAuthTestStatus(t, response, tc.want[i])
				requireAuthTestNoStore(t, response)
				if tc.want[i] == f {
					requireLinkRouteError(t, response, f, "FORBIDDEN")
					requireLinksUnchanged(t, s)
				}
			}
		})
	}
}

// TestContentLinkViewerCannotChangeLinks: every PUT of a viewer is 403 and the
// links read back as before.
func TestContentLinkViewerCannotChangeLinks(t *testing.T) {
	s := newLinkFixture(t, authTestSystemRole(t, rbactest.Viewer))
	for _, r := range linkRoutes {
		if r.write() {
			requireLinkRouteError(t, s.call(r, linkContentID), http.StatusForbidden, "FORBIDDEN")
		}
	}
	requireLinksUnchanged(t, s)
	requireLinkIDs(t, s.call(linkRoutes[0], linkContentID), linkCategoryA)
	requireLinkIDs(t, s.call(linkRoutes[2], linkContentID), linkTagA)
}

// TestContentLinkEditorAndAdminReplaceAndRead: PUT replaces the set and GET
// reads it back; [] clears it.
func TestContentLinkEditorAndAdminReplaceAndRead(t *testing.T) {
	for _, role := range []string{rbactest.Editor, rbactest.Admin} {
		t.Run(role, func(t *testing.T) {
			s := newLinkFixture(t, authTestSystemRole(t, role))
			requireLinkIDs(t, s.call(linkRoutes[1], linkContentID), linkCategoryB)
			requireLinkIDs(t, s.call(linkRoutes[0], linkContentID), linkCategoryB)
			requireLinkIDs(t, s.call(linkRoutes[3], linkContentID), linkTagB)
			requireLinkIDs(t, s.call(linkRoutes[2], linkContentID), linkTagB)

			both := s.as(http.MethodPut, linkRoutes[1].at(linkContentID), `{"categories":["`+linkCategoryB+`","`+linkCategoryA+`"]}`)
			requireAuthTestStatus(t, both, http.StatusOK)
			requireLinkIDs(t, both, linkCategoryA, linkCategoryB)
			cleared := s.as(http.MethodPut, linkRoutes[3].at(linkContentID), `{"tags":[]}`)
			requireAuthTestStatus(t, cleared, http.StatusOK)
			requireAuthTestNoStore(t, cleared)
			if cleared.Body.String() != `{"data":[]}` {
				t.Fatalf("clear: %s", cleared.Body.String())
			}
			// The Content routes keep working next to the link routes.
			get := s.as(http.MethodGet, "/api/v1/contents/"+linkContentID, "")
			requireAuthTestStatus(t, get, http.StatusOK)
			requireAuthTestNoStore(t, get)
		})
	}
}

// TestContentLinkReadNeedsOnlyContentRead: a custom role with content.read and
// no categories.read or tags.read reads the links but cannot replace them.
func TestContentLinkReadNeedsOnlyContentRead(t *testing.T) {
	s := newLinkFixture(t, authzRole("content-reader", rbac.ContentRead))
	requireLinkIDs(t, s.call(linkRoutes[0], linkContentID), linkCategoryA)
	requireLinkIDs(t, s.call(linkRoutes[2], linkContentID), linkTagA)
	requireLinkRouteError(t, s.call(linkRoutes[1], linkContentID), http.StatusForbidden, "FORBIDDEN")
	requireLinkRouteError(t, s.call(linkRoutes[3], linkContentID), http.StatusForbidden, "FORBIDDEN")
	requireLinksUnchanged(t, s)
}

// TestContentLinkEachRouteRequiresItsPermission: every permission but the
// required one is 403 and changes nothing, taxonomy permissions included; the
// required one alone is enough.
func TestContentLinkEachRouteRequiresItsPermission(t *testing.T) {
	for _, r := range linkRoutes {
		t.Run(r.name+" requires "+string(r.perm), func(t *testing.T) {
			denied := newLinkFixture(t, authzRole("everything-else", permissionsExcept(r.perm)...))
			requireLinkRouteError(t, denied.call(r, linkContentID), http.StatusForbidden, "FORBIDDEN")
			requireLinksUnchanged(t, denied)

			allowed := newLinkFixture(t, authzRole("only-"+string(r.perm), r.perm))
			response := allowed.call(r, linkContentID)
			requireAuthTestStatus(t, response, http.StatusOK)
			requireAuthTestNoStore(t, response)
		})
	}
}

// TestContentLinkUserWithoutRolesIsForbidden: a valid session without any role
// gets 403 on every route, also for malformed and unknown ids, because
// authorization runs before ID validation. With the permission the same ids
// give 400 and 404.
func TestContentLinkUserWithoutRolesIsForbidden(t *testing.T) {
	none := newLinkFixture(t)
	admin := newLinkAdminFixture(t)
	for _, r := range linkRoutes {
		for id, want := range map[string]int{linkContentID: http.StatusOK, linkMalformed: http.StatusBadRequest, linkUnknownID: http.StatusNotFound} {
			t.Run(r.name+" id "+id, func(t *testing.T) {
				requireLinkRouteError(t, none.call(r, id), http.StatusForbidden, "FORBIDDEN")
				response := admin.call(r, id)
				requireAuthTestStatus(t, response, want)
				requireAuthTestNoStore(t, response)
				if want != http.StatusOK {
					requireLinkRouteError(t, response, want, map[int]string{400: "VALIDATION_ERROR", 404: "NOT_FOUND"}[want])
				}
			})
		}
	}
	if none.repo.calls != 0 {
		t.Fatalf("forbidden requests reached the repository %d times", none.repo.calls)
	}
	requireLinksUnchanged(t, none)
}

// TestContentLinkAuthorizerFailureIs500: a failing authorizer fails closed with
// a generic 500 on all four routes and nothing reaches the repository.
func TestContentLinkAuthorizerFailureIs500(t *testing.T) {
	s := newLinkAdminFixture(t)
	s.checker.err = errors.New("pq: password authentication failed for user secret-user")
	for _, r := range linkRoutes {
		t.Run(r.name, func(t *testing.T) {
			response := s.call(r, linkContentID)
			requireLinkRouteError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(response.Body.String(), "secret-user") {
				t.Fatalf("detail leaked: %s", response.Body.String())
			}
		})
	}
	if s.repo.calls != 0 {
		t.Fatalf("failed authorization reached the repository %d times", s.repo.calls)
	}
	requireLinksUnchanged(t, s)
}

// TestContentLinkNoStoreAndRequestIDOnEveryStatus covers 200, 400, 403, 404 and
// 500 of the four routes; 401 and 403 from the middleware are checked above.
func TestContentLinkNoStoreAndRequestIDOnEveryStatus(t *testing.T) {
	f := newLinkAdminFixture(t)
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"400 id get", http.MethodGet, linkRoutes[0].at(linkMalformed), "", 400, "VALIDATION_ERROR"},
		{"400 id put", http.MethodPut, linkRoutes[3].at(linkMalformed), `{"tags":[]}`, 400, "VALIDATION_ERROR"},
		{"400 required", http.MethodPut, linkRoutes[1].at(linkContentID), `{}`, 400, "VALIDATION_ERROR"},
		{"400 type", http.MethodPut, linkRoutes[1].at(linkContentID), `{"categories":"x"}`, 400, "VALIDATION_ERROR"},
		{"400 uuid", http.MethodPut, linkRoutes[3].at(linkContentID), `{"tags":["x"]}`, 400, "VALIDATION_ERROR"},
		{"400 unique", http.MethodPut, linkRoutes[3].at(linkContentID), `{"tags":["` + linkTagA + `","` + linkTagA + `"]}`, 400, "VALIDATION_ERROR"},
		{"400 exists", http.MethodPut, linkRoutes[1].at(linkContentID), `{"categories":["` + linkUnknownID + `"]}`, 400, "VALIDATION_ERROR"},
		{"400 json", http.MethodPut, linkRoutes[1].at(linkContentID), `{`, 400, "VALIDATION_ERROR"},
		{"404 get categories", http.MethodGet, linkRoutes[0].at(linkUnknownID), "", 404, "NOT_FOUND"},
		{"404 get tags", http.MethodGet, linkRoutes[2].at(linkUnknownID), "", 404, "NOT_FOUND"},
		{"404 put", http.MethodPut, linkRoutes[1].at(linkUnknownID), `{"categories":[]}`, 404, "NOT_FOUND"},
		{"404 beats exists", http.MethodPut, linkRoutes[3].at(linkUnknownID), `{"tags":["` + linkUnknownID + `"]}`, 404, "NOT_FOUND"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireLinkRouteError(t, f.as(tc.method, tc.path, tc.body), tc.status, tc.code)
		})
	}
	// Only the exists and the two 404 PUTs reached the repository; none changed it.
	want := newContentLinkRepo()
	if f.repo.writes != 3 || !reflect.DeepEqual(f.repo.catLinks, want.catLinks) || !reflect.DeepEqual(f.repo.tagLinks, want.tagLinks) {
		t.Fatalf("links changed: writes=%d categories=%v tags=%v", f.repo.writes, f.repo.catLinks, f.repo.tagLinks)
	}

	// 500 from the repository: no detail in the body.
	f.repo.err = errors.New("connection to 10.0.0.1 refused")
	for _, r := range linkRoutes {
		response := f.call(r, linkContentID)
		requireLinkRouteError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
		if strings.Contains(response.Body.String(), "10.0.0.1") {
			t.Fatalf("%s leaked detail: %s", r.name, response.Body.String())
		}
	}
}
