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
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"

	"github.com/gin-gonic/gin"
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
	hashErr  error // returned by UpdatePasswordHash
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
func (r *authTestIdentityRepo) ReplaceSession(_ context.Context, s *identity.Session, old *[32]byte) error {
	if old != nil {
		delete(r.sessions, *old)
	}
	r.sessions[s.TokenHash] = *s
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
type authTestContentRepo struct {
	items      []content.Content
	deleted    map[string]bool
	referenced map[string]bool // soft-deleted IDs media still references
	writes     int             // Update and Delete calls that reached the repository

	transitions int // lifecycle calls that reached the repository
}

func (r *authTestContentRepo) live(id string) int {
	for i, c := range r.items {
		if c.ID == id && !r.deleted[id] {
			return i
		}
	}
	return -1
}

func (r *authTestContentRepo) Update(_ context.Context, id string, p content.UpdateParams) (content.Content, error) {
	r.writes++
	i := r.live(id)
	if i < 0 {
		return content.Content{}, content.ErrNotFound
	}
	if p.Title != nil {
		r.items[i].Title = *p.Title
	}
	if p.Slug != nil {
		r.items[i].Slug = *p.Slug
	}
	if p.Body != nil {
		r.items[i].Body = *p.Body
	}
	if p.Status != nil {
		r.items[i].Status = content.Status(*p.Status)
	}
	r.items[i].UpdatedAt = r.items[i].UpdatedAt.Add(time.Hour)
	return r.items[i], nil
}

func (r *authTestContentRepo) Delete(_ context.Context, id string) error {
	r.writes++
	if r.live(id) < 0 {
		return content.ErrNotFound
	}
	if r.deleted == nil {
		r.deleted = map[string]bool{}
	}
	r.deleted[id] = true
	return nil
}

func (r *authTestContentRepo) Create(_ context.Context, c content.Content) (content.Content, error) {
	c.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.items)+1)
	c.CreatedAt = time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC)
	c.UpdatedAt = c.CreatedAt
	r.items = append(r.items, c)
	return c, nil
}
func (r *authTestContentRepo) ByID(_ context.Context, id string) (content.Content, error) {
	if i := r.live(id); i >= 0 {
		return r.items[i], nil
	}
	return content.Content{}, content.ErrNotFound
}
func (r *authTestContentRepo) List(_ context.Context, p content.ListParams) (content.ListResult, error) {
	var live []content.Content
	for _, c := range r.items {
		if !r.deleted[c.ID] {
			live = append(live, c)
		}
	}
	start := min((p.Page-1)*p.PerPage, len(live))
	end := min(start+p.PerPage, len(live))
	return content.ListResult{Items: live[start:end], Total: len(live)}, nil
}

// authTestRole is one role assignment of the fixture user: a name and the
// permissions the role maps to.
type authTestRole struct {
	Name        string
	Permissions []rbac.Permission
}

// authTestSystemRole returns a system role with the permission set that
// rbac.SystemRoles defines, so the matrix under test comes from the code mapping.
func authTestSystemRole(t *testing.T, name string) authTestRole {
	t.Helper()
	for _, r := range rbactest.Roles() {
		if r.Name == name {
			return authTestRole{Name: r.Name, Permissions: r.Permissions}
		}
	}
	t.Fatalf("no system role %q", name)
	return authTestRole{}
}

// authTestChecker is a fake rbac.PermissionChecker. The fixture user holds
// exactly the listed roles and the permission is the union over those roles.
// Role names are never inspected.
type authTestChecker struct {
	roles []authTestRole
	calls int
	err   error // returned by every question when set
}

func (c *authTestChecker) UserHasPermission(_ context.Context, userID string, name rbac.Permission) (bool, error) {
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

type authTestFixture struct {
	router  *gin.Engine
	repo    *authTestContentRepo
	checker *authTestChecker
}

// newAuthTestFixture wires NewRouter the way cmd/api/main.go does, with the
// real identityhttp Auth() and CSRF() middleware, the real
// rbac.AuthorizationService over a fake checker and in-memory repositories.
// The logged-in user holds exactly the given roles; no roles means no
// permissions.
func newAuthTestFixture(t *testing.T, roles ...authTestRole) authTestFixture {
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
	contentRepo := &authTestContentRepo{}
	checker := &authTestChecker{roles: roles}
	authz := rbac.NewAuthorizationService(checker)
	auth := identityhttp.New(identity.NewService(identityRepo, 24*time.Hour), authTestOrigin, false, authz)
	contents := contenthttp.New(content.NewService(contentRepo), auth.Auth(), auth.CSRF(), authz)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, contents)
	return authTestFixture{router: router, repo: contentRepo, checker: checker}
}

// newAdminAuthTestFixture is the fixture of the behavior tests: the user holds
// the system admin role, whose four content permissions come from the mapping.
func newAdminAuthTestFixture(t *testing.T) authTestFixture {
	t.Helper()
	return newAuthTestFixture(t, authTestSystemRole(t, rbactest.Admin))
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

// requireAuthorizerNotAsked checks that no request so far reached the
// permission checker, so CSRF and Origin rejections come before authorization.
func requireAuthorizerNotAsked(t *testing.T, f authTestFixture) {
	t.Helper()
	if f.checker.calls != 0 {
		t.Fatalf("permission checker was asked %d time(s) before the request passed CSRF", f.checker.calls)
	}
}

func TestContentUnauthenticatedReads(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	for _, path := range []string{"/api/v1/contents", "/api/v1/contents/00000000-0000-4000-8000-000000000001"} {
		t.Run("GET "+path, func(t *testing.T) {
			requireAuthTestError(t, f.do(http.MethodGet, path, "", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
}

func TestContentUnauthenticatedCreate(t *testing.T) {
	f := newAdminAuthTestFixture(t)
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
	f := newAdminAuthTestFixture(t)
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
	requireAuthorizerNotAsked(t, f)
	t.Run("nothing created", func(t *testing.T) { requireNoContents(t, f, cookie) })
}

func TestContentCreateAndReadAuthenticated(t *testing.T) {
	f := newAdminAuthTestFixture(t)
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
	f := newAdminAuthTestFixture(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/contents"},
		{http.MethodGet, "/api/v1/contents/00000000-0000-4000-8000-000000000001"},
		{http.MethodPost, "/api/v1/contents"},
		{http.MethodPatch, "/api/v1/contents/00000000-0000-4000-8000-000000000001"},
		{http.MethodDelete, "/api/v1/contents/00000000-0000-4000-8000-000000000001"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := f.do(tc.method, tc.path, authTestBody, nil, map[string]string{
				"Origin": authTestOrigin, "Content-Type": "application/json",
			})
			requireAuthTestError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
			requireAuthTestNoStore(t, response)
		})
	}
	requireAuthorizerNotAsked(t, f)
}

func TestContentNoStoreCSRFRejections(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	cookie, token := f.login(t)
	defer requireAuthorizerNotAsked(t, f)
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

// createOne creates one entry as the logged-in user.
func (f authTestFixture) createOne(t *testing.T, cookie *http.Cookie, token string) authTestContent {
	t.Helper()
	response := f.do(http.MethodPost, "/api/v1/contents", authTestBody, cookie, map[string]string{
		"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json",
	})
	requireAuthTestStatus(t, response, http.StatusCreated)
	var created authTestContent
	decodeAuthTestData(t, response, &created)
	return created
}

const authTestPatchBody = `{"title":"Changed"}`

// requireUntouched checks that a rejected PATCH or DELETE changed nothing.
func requireUntouched(t *testing.T, f authTestFixture, want authTestContent) {
	t.Helper()
	if f.repo.writes != 0 || len(f.repo.deleted) != 0 {
		t.Fatalf("rejected request reached the repository: writes=%d deleted=%v", f.repo.writes, f.repo.deleted)
	}
	c := f.repo.items[0]
	if got := (authTestContent{ID: c.ID, Title: c.Title, Slug: c.Slug, Body: c.Body, Status: string(c.Status)}); got != want {
		t.Fatalf("content changed: %+v want %+v", got, want)
	}
}

func TestContentUnauthenticatedPatchAndDelete(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	cookie, token := f.login(t)
	created := f.createOne(t, cookie, token)
	for _, tc := range []struct{ method, body string }{
		{http.MethodPatch, authTestPatchBody},
		{http.MethodDelete, ""},
	} {
		t.Run(tc.method+" without session cookie", func(t *testing.T) {
			// A valid CSRF token and Origin do not replace the session.
			response := f.do(tc.method, "/api/v1/contents/"+created.ID, tc.body, nil, map[string]string{
				"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json",
			})
			requireAuthTestError(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
			requireAuthTestNoStore(t, response)
		})
	}
	requireUntouched(t, f, created)
}

func TestContentPatchAndDeleteCSRFRejections(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	cookie, token := f.login(t)
	created := f.createOne(t, cookie, token)
	f.checker.calls = 0
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		for _, tc := range []struct {
			name    string
			headers map[string]string
		}{
			{"missing X-CSRF-Token", map[string]string{"Origin": authTestOrigin}},
			{"wrong X-CSRF-Token", map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": "wrong-" + token}},
			{"foreign Origin", map[string]string{"Origin": "https://evil.example.test", "X-CSRF-Token": token}},
			{"no Origin and no Referer", map[string]string{"X-CSRF-Token": token}},
		} {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				tc.headers["Content-Type"] = "application/json"
				body := ""
				if method == http.MethodPatch {
					body = authTestPatchBody
				}
				response := f.do(method, "/api/v1/contents/"+created.ID, body, cookie, tc.headers)
				requireAuthTestError(t, response, http.StatusForbidden, "FORBIDDEN")
				requireAuthTestNoStore(t, response)
			})
		}
	}
	requireAuthorizerNotAsked(t, f)
	requireUntouched(t, f, created)
}

func TestContentPatchAndDeleteAuthenticated(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	cookie, token := f.login(t)
	created := f.createOne(t, cookie, token)
	headers := map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json"}

	response := f.do(http.MethodPatch, "/api/v1/contents/"+created.ID, authTestPatchBody, cookie, headers)
	requireAuthTestStatus(t, response, http.StatusOK)
	requireAuthTestNoStore(t, response)
	var patched authTestContent
	decodeAuthTestData(t, response, &patched)
	if want := (authTestContent{ID: created.ID, Title: "Changed", Slug: created.Slug, Body: created.Body, Status: created.Status}); patched != want {
		t.Fatalf("patched=%+v want=%+v", patched, want)
	}

	response = f.do(http.MethodDelete, "/api/v1/contents/"+created.ID, "", cookie, headers)
	requireAuthTestStatus(t, response, http.StatusNoContent)
	requireAuthTestNoStore(t, response)
	if response.Body.Len() != 0 {
		t.Fatalf("204 with body %q", response.Body.String())
	}
	if len(f.repo.items) != 1 || !f.repo.deleted[created.ID] {
		t.Fatalf("soft delete expected, items=%d deleted=%v", len(f.repo.items), f.repo.deleted)
	}

	requireAuthTestError(t, f.do(http.MethodGet, "/api/v1/contents/"+created.ID, "", cookie, nil), http.StatusNotFound, "NOT_FOUND")
	requireAuthTestError(t, f.do(http.MethodPatch, "/api/v1/contents/"+created.ID, authTestPatchBody, cookie, headers), http.StatusNotFound, "NOT_FOUND")
	requireAuthTestError(t, f.do(http.MethodDelete, "/api/v1/contents/"+created.ID, "", cookie, headers), http.StatusNotFound, "NOT_FOUND")

	list := f.do(http.MethodGet, "/api/v1/contents", "", cookie, nil)
	requireAuthTestStatus(t, list, http.StatusOK)
	var data struct {
		Items      []authTestContent `json:"items"`
		Pagination struct {
			Total      int `json:"total"`
			TotalPages int `json:"total_pages"`
		} `json:"pagination"`
	}
	decodeAuthTestData(t, list, &data)
	if len(data.Items) != 0 || data.Pagination.Total != 0 || data.Pagination.TotalPages != 0 {
		t.Fatalf("deleted content still listed: %+v", data)
	}
}

func (r *authTestContentRepo) Undelete(_ context.Context, id string) (content.Content, error) {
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

func (r *authTestContentRepo) Purge(_ context.Context, id string) error {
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

func (r *authTestContentRepo) ListDeleted(_ context.Context, page, perPage int) (content.DeletedListResult, error) {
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

func (r *authTestIdentityRepo) UpdatePasswordHash(_ context.Context, _, old, new string) error {
	if r.hashErr != nil {
		return r.hashErr
	}
	if r.user.PasswordHash == old {
		r.user.PasswordHash = new
	}
	return nil
}

func (r *authTestIdentityRepo) ChangePassword(_ context.Context, _, old, new string, _ [32]byte) error {
	if r.user.PasswordHash != old {
		return identity.ErrNotFound
	}
	r.user.PasswordHash = new
	return nil
}

func (r *authTestIdentityRepo) UpdateDisplayName(_ context.Context, _, name string) error {
	r.user.DisplayName = name
	return nil
}

func (r *authTestIdentityRepo) SetAvatar(context.Context, string, string, []byte) error { return nil }
func (r *authTestIdentityRepo) DeleteAvatar(context.Context, string) error              { return nil }
func (r *authTestIdentityRepo) Avatar(context.Context, string) (identity.Avatar, error) {
	return identity.Avatar{}, identity.ErrNotFound
}
