package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/shared/apperror"
)

// mgmtActorID is the logged-in user of every management fixture.
var mgmtActorID = mgmtUID(1001)

// The session is seeded into the identity repository, so fixtures skip the
// Argon2id login. The real login is covered by the Content tests.
var (
	mgmtSessionToken = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	mgmtCSRFToken    = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
)

var (
	mgmtAuthOnce   sync.Once
	mgmtAuthShared *identityhttp.Handler
)

// mgmtAuth returns the Identity handler holding the seeded session. It is
// built once because identity.NewService hashes a dummy password, which is slow
// under -race. It is stateless for the requests these tests send.
func mgmtAuth() *identityhttp.Handler {
	mgmtAuthOnce.Do(func() {
		repo := &authTestIdentityRepo{
			user:     identity.UserRecord{User: identity.User{ID: mgmtActorID, Email: authTestEmail}, Active: true},
			sessions: make(map[[32]byte]identity.Session),
		}
		tokenHash := sha256.Sum256([]byte(mgmtSessionToken))
		now := time.Now()
		repo.sessions[tokenHash] = identity.Session{
			TokenHash: tokenHash, User: repo.user.User, Active: true,
			CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour), CSRFToken: mgmtCSRFToken,
		}
		mgmtAuthShared = identityhttp.New(identity.NewService(repo, 24*time.Hour), authTestOrigin, false, nil)
	})
	return mgmtAuthShared
}

// mgmtChecker is the fake rbac.PermissionChecker over the same in-memory
// state the management service uses, so the middleware and the in-transaction
// check always agree. It counts calls to prove CSRF is checked first.
type mgmtChecker struct {
	db    *mgmtDB
	calls int
}

func (c *mgmtChecker) UserHasPermission(_ context.Context, userID string, name rbac.Permission) (bool, error) {
	c.calls++
	for roleID := range c.db.userRoles[userID] {
		if slices.Contains(c.db.roles[roleID].Permissions, string(name)) {
			return true, nil
		}
	}
	return false, nil
}

// mgmtFixture wires NewRouter the way cmd/api/main.go does: the real Identity
// Auth() and CSRF(), the real rbac.AuthorizationService, the real management
// service and handler, over in-memory repositories. The logged-in actor holds
// the roles that setup returns.
type mgmtFixture struct {
	authTestFixture
	db      *mgmtDB
	mcheck  *mgmtChecker
	cookie  *http.Cookie
	token   string
	role    string // a custom role the actor does not hold, with content.read
	user    string // an active user without roles
	otherID string // a second active admin
}

func newMgmtFixture(t *testing.T, setup func(db *mgmtDB) []string) mgmtFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := newMgmtDB()
	f := mgmtFixture{db: db, mcheck: &mgmtChecker{db: db}}
	f.role = db.addRole("Support", "content.read")
	f.user = db.addUser(2, true)
	f.otherID = db.addUser(3, true, mgmtAdminRole)
	var actorRoles []string
	if setup != nil {
		actorRoles = setup(db)
	}
	db.addUser(1, true, actorRoles...)
	auth := mgmtAuth()
	authz := rbac.NewAuthorizationService(f.mcheck)
	contentRepo := &authTestContentRepo{}
	contents := contenthttp.New(content.NewService(contentRepo), auth.Auth(), auth.CSRF(), authz)
	manage := rbachttp.NewManagementHandler(management.NewService(db), auth.Auth(), auth.CSRF(), authz)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, contents, manage)
	f.authTestFixture = authTestFixture{router: router, repo: contentRepo}
	f.cookie = &http.Cookie{Name: identityhttp.CookieName, Value: mgmtSessionToken}
	f.token = mgmtCSRFToken
	return f
}

// newMgmtAdminFixture logs in a user holding the system admin role.
func newMgmtAdminFixture(t *testing.T) mgmtFixture {
	t.Helper()
	return newMgmtFixture(t, func(*mgmtDB) []string { return []string{mgmtAdminRole} })
}

func (f mgmtFixture) headers() map[string]string {
	return map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": f.token, "Content-Type": "application/json"}
}

// call sends the request as the logged-in actor. Writes carry valid CSRF and Origin.
func (f mgmtFixture) call(method, path, body string) *httptest.ResponseRecorder {
	var headers map[string]string
	if method != http.MethodGet {
		headers = f.headers()
	}
	return f.do(method, path, body, f.cookie, headers)
}

func mgmtRolePath(id string) string { return "/api/v1/roles/" + id }

func mgmtUserRolesPath(id string) string { return "/api/v1/users/" + id + "/roles" }

// mgmtRoleJSON is the documented role object.
type mgmtRoleJSON struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

var mgmtRoleKeys = []string{"created_at", "description", "id", "is_system", "name", "permissions", "updated_at"}

func decodeRole(t *testing.T, response *httptest.ResponseRecorder) mgmtRoleJSON {
	t.Helper()
	var role mgmtRoleJSON
	decodeAuthTestData(t, response, &role)
	var keys map[string]json.RawMessage
	decodeAuthTestData(t, response, &keys)
	got := make([]string, 0, len(keys))
	for k := range keys {
		got = append(got, k)
	}
	slices.Sort(got)
	if !slices.Equal(got, mgmtRoleKeys) {
		t.Fatalf("role keys = %v, want %v", got, mgmtRoleKeys)
	}
	if string(keys["permissions"]) == "null" {
		t.Fatal("permissions is null")
	}
	return role
}

func decodeRoles(t *testing.T, response *httptest.ResponseRecorder) []mgmtRoleJSON {
	t.Helper()
	requireAuthTestStatus(t, response, http.StatusOK)
	var raw []map[string]json.RawMessage
	decodeAuthTestData(t, response, &raw)
	if raw == nil {
		t.Fatalf("data is not an array: %s", response.Body.String())
	}
	var roles []mgmtRoleJSON
	decodeAuthTestData(t, response, &roles)
	for i, item := range raw {
		keys := make([]string, 0, len(item))
		for k := range item {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, mgmtRoleKeys) || string(item["permissions"]) == "null" {
			t.Fatalf("role %d has keys %v / permissions %s", i, keys, item["permissions"])
		}
	}
	return roles
}

func roleNames(roles []mgmtRoleJSON) []string {
	out := []string{}
	for _, r := range roles {
		out = append(out, r.Name)
	}
	return out
}

// requireError checks the error envelope: status, code, request_id, the exact
// details and no-store.
func requireError(t *testing.T, response *httptest.ResponseRecorder, status int, code string, details ...apperror.FieldError) {
	t.Helper()
	requireAuthTestError(t, response, status, code)
	requireAuthTestNoStore(t, response)
	var body struct {
		Error struct {
			Details []apperror.FieldError `json:"details"`
		} `json:"error"`
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.RequestID == "" {
		t.Fatalf("error without request_id: %s", response.Body.String())
	}
	if !slices.Equal(body.Error.Details, details) && (len(body.Error.Details) != 0 || len(details) != 0) {
		t.Fatalf("details = %v, want %v (%s)", body.Error.Details, details, response.Body.String())
	}
}

func fe(field, code string) apperror.FieldError { return apperror.FieldError{Field: field, Code: code} }

// requireNoChange compares the whole in-memory state with an earlier snapshot.
func requireNoChange(t *testing.T, f mgmtFixture, before *mgmtDB) {
	t.Helper()
	if !slices.EqualFunc(mustRoles(f.db), mustRoles(before), func(a, b management.Role) bool {
		return a.ID == b.ID && a.Name == b.Name && a.Description == b.Description && a.IsSystem == b.IsSystem &&
			slices.Equal(a.Permissions, b.Permissions) && a.UpdatedAt.Equal(b.UpdatedAt)
	}) {
		t.Fatal("roles changed")
	}
	for user, roles := range before.userRoles {
		if len(roles) != len(f.db.userRoles[user]) {
			t.Fatalf("roles of %s changed: %v -> %v", user, roles, f.db.userRoles[user])
		}
		for r := range roles {
			if !f.db.userRoles[user][r] {
				t.Fatalf("roles of %s changed: %v -> %v", user, roles, f.db.userRoles[user])
			}
		}
	}
}

func mustRoles(db *mgmtDB) []management.Role {
	roles, _ := db.ListRoles(context.Background())
	return roles
}

// mgmtRoute is one management route with the permission it requires.
type mgmtRoute struct {
	name, method, path, body string
	perm                     rbac.Permission
	ok                       int
}

func (r mgmtRoute) write() bool { return r.method != http.MethodGet }

// mgmtRoutes lists all eight routes. {role} is a custom role the actor does
// not hold and {user} an active user without roles.
var mgmtRoutes = []mgmtRoute{
	{"GET permissions", http.MethodGet, "/api/v1/permissions", "", rbac.RolesRead, http.StatusOK},
	{"GET roles", http.MethodGet, "/api/v1/roles", "", rbac.RolesRead, http.StatusOK},
	{"POST roles", http.MethodPost, "/api/v1/roles", `{"name":"New"}`, rbac.RolesManage, http.StatusCreated},
	{"PATCH role", http.MethodPatch, "/api/v1/roles/{role}", `{"description":"d"}`, rbac.RolesManage, http.StatusOK},
	{"DELETE role", http.MethodDelete, "/api/v1/roles/{role}", "", rbac.RolesManage, http.StatusNoContent},
	{"PUT role permissions", http.MethodPut, "/api/v1/roles/{role}/permissions", `{"permissions":["content.read"]}`, rbac.RolesManage, http.StatusOK},
	{"GET user roles", http.MethodGet, "/api/v1/users/{user}/roles", "", rbac.UsersRolesRead, http.StatusOK},
	{"PUT user roles", http.MethodPut, "/api/v1/users/{user}/roles", `{"roles":["` + mgmtViewerRole + `"]}`, rbac.UsersRolesManage, http.StatusOK},
}

func (f mgmtFixture) path(r mgmtRoute) string {
	return strings.NewReplacer("{role}", f.role, "{user}", f.user).Replace(r.path)
}

// TestManagementEachRouteRequiresItsPermission: every other permission without
// the required one is 403 and changes nothing; only the required one suffices.
func TestManagementEachRouteRequiresItsPermission(t *testing.T) {
	for _, r := range mgmtRoutes {
		t.Run(r.name+" requires "+string(r.perm), func(t *testing.T) {
			denied := newMgmtFixture(t, func(db *mgmtDB) []string {
				var perms []string
				for _, d := range rbac.Catalog() {
					if d.Name != r.perm {
						perms = append(perms, string(d.Name))
					}
				}
				return []string{db.addRole("everything-else", perms...)}
			})
			before := denied.db.snapshot()
			requireError(t, denied.call(r.method, denied.path(r), r.body), http.StatusForbidden, "FORBIDDEN")
			if len(denied.db.calls) != 0 {
				t.Fatalf("denied request reached the repository: %v", denied.db.calls)
			}
			requireNoChange(t, denied, before)

			allowed := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("only", string(r.perm))} })
			response := allowed.call(r.method, allowed.path(r), r.body)
			requireAuthTestStatus(t, response, r.ok)
			requireAuthTestNoStore(t, response)
		})
	}
}

func TestManagementUserWithoutRolesIsForbiddenEverywhere(t *testing.T) {
	f := newMgmtFixture(t, nil)
	for _, r := range mgmtRoutes {
		t.Run(r.name, func(t *testing.T) {
			requireError(t, f.call(r.method, f.path(r), r.body), http.StatusForbidden, "FORBIDDEN")
		})
	}
	// Authorization comes before id and body validation.
	requireError(t, f.call(http.MethodPatch, mgmtRolePath("nope"), `{`), http.StatusForbidden, "FORBIDDEN")
	requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(mgmtUID(999)), `{}`), http.StatusForbidden, "FORBIDDEN")
}

func TestManagementUnauthenticatedIs401(t *testing.T) {
	f := newMgmtAdminFixture(t)
	for _, r := range mgmtRoutes {
		t.Run(r.name+" without session", func(t *testing.T) {
			headers := map[string]string{}
			if r.write() {
				headers = f.headers()
			}
			requireError(t, f.do(r.method, f.path(r), r.body, nil, headers), http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
	if f.mcheck.calls != 0 {
		t.Fatalf("authorizer asked %d time(s) without a session", f.mcheck.calls)
	}
}

func TestManagementCSRFAndOriginAreCheckedBeforePermissions(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	for _, r := range mgmtRoutes {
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
			{"foreign Referer", map[string]string{"Referer": "https://evil.example.test/", "X-CSRF-Token": f.token}},
		} {
			t.Run(r.name+" "+tc.name, func(t *testing.T) {
				tc.headers["Content-Type"] = "application/json"
				requireError(t, f.do(r.method, f.path(r), r.body, f.cookie, tc.headers), http.StatusForbidden, "FORBIDDEN")
			})
		}
	}
	if f.mcheck.calls != 0 {
		t.Fatalf("authorizer asked %d time(s) before the request passed CSRF", f.mcheck.calls)
	}
	requireNoChange(t, f, before)
}

func TestManagementReadsNeedNoCSRF(t *testing.T) {
	f := newMgmtAdminFixture(t)
	for _, r := range mgmtRoutes {
		if r.write() {
			continue
		}
		requireAuthTestStatus(t, f.do(r.method, f.path(r), "", f.cookie, nil), http.StatusOK)
	}
}

func TestManagementSystemRoleMatrix(t *testing.T) {
	// The real mapping: admin has all four management permissions, editor and
	// viewer none.
	for _, tc := range []struct {
		role string
		id   string
		want [8]int
	}{
		{"admin", mgmtAdminRole, [8]int{200, 200, 201, 200, 204, 200, 200, 200}},
		{"editor", mgmtEditorRole, [8]int{403, 403, 403, 403, 403, 403, 403, 403}},
		{"viewer", mgmtViewerRole, [8]int{403, 403, 403, 403, 403, 403, 403, 403}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			for i, r := range mgmtRoutes {
				f := newMgmtFixture(t, func(*mgmtDB) []string { return []string{tc.id} })
				requireAuthTestStatus(t, f.call(r.method, f.path(r), r.body), tc.want[i])
			}
		})
	}
}

func TestManagementAdminNameIsNotABypass(t *testing.T) {
	for _, name := range []string{"admin", "Admin", "ADMIN"} {
		f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole(name)} })
		for _, r := range mgmtRoutes {
			requireError(t, f.call(r.method, f.path(r), r.body), http.StatusForbidden, "FORBIDDEN")
		}
	}
}

func TestManagementListPermissions(t *testing.T) {
	f := newMgmtAdminFixture(t)
	response := f.call(http.MethodGet, "/api/v1/permissions", "")
	requireAuthTestStatus(t, response, http.StatusOK)
	requireAuthTestNoStore(t, response)
	var raw []map[string]string
	decodeAuthTestData(t, response, &raw)
	if len(raw) != 20 {
		t.Fatalf("%d permissions, want 20", len(raw))
	}
	var got []string
	for _, item := range raw {
		if len(item) != 2 || item["name"] == "" || item["description"] == "" {
			t.Fatalf("item = %v, want exactly name and description", item)
		}
		got = append(got, item["name"])
	}
	var want []string
	for _, d := range rbac.Catalog() {
		want = append(want, string(d.Name))
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
}

func TestManagementListRoles(t *testing.T) {
	f := newMgmtAdminFixture(t)
	f.db.addRole("Alpha")
	f.db.addRole("alpha", "roles.read", "content.update", "content.create")
	response := f.call(http.MethodGet, "/api/v1/roles", "")
	requireAuthTestNoStore(t, response)
	roles := decodeRoles(t, response)
	if got, want := roleNames(roles), []string{"Alpha", "Support", "admin", "alpha", "editor", "viewer"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for _, r := range roles {
		if !slices.IsSorted(r.Permissions) {
			t.Fatalf("%s permissions not sorted: %v", r.Name, r.Permissions)
		}
		if r.Name == "alpha" && !slices.Equal(r.Permissions, []string{"content.create", "content.update", "roles.read"}) {
			t.Fatalf("alpha permissions = %v", r.Permissions)
		}
		if _, err := time.Parse(time.RFC3339Nano, r.CreatedAt); err != nil || !strings.HasSuffix(r.CreatedAt, "Z") {
			t.Fatalf("created_at = %q", r.CreatedAt)
		}
	}
	// Same-name roles order by id.
	g := newMgmtAdminFixture(t)
	first, second := g.db.addRole("Same"), g.db.addRole("Same")
	got := decodeRoles(t, g.call(http.MethodGet, "/api/v1/roles", ""))
	var ids []string
	for _, r := range got {
		if r.Name == "Same" {
			ids = append(ids, r.ID)
		}
	}
	if !slices.Equal(ids, []string{first, second}) {
		t.Fatalf("ids = %v, want %v", ids, []string{first, second})
	}
}

func TestManagementCreateRole(t *testing.T) {
	f := newMgmtAdminFixture(t)
	response := f.call(http.MethodPost, "/api/v1/roles", `{"name":"  Support Lead  ","description":"Leads support"}`)
	requireAuthTestStatus(t, response, http.StatusCreated)
	requireAuthTestNoStore(t, response)
	role := decodeRole(t, response)
	if role.Name != "Support Lead" || role.Description != "Leads support" || role.IsSystem || role.ID == "" ||
		role.Permissions == nil || len(role.Permissions) != 0 {
		t.Fatalf("role = %+v", role)
	}
	listed := decodeRoles(t, f.call(http.MethodGet, "/api/v1/roles", ""))
	if !slices.Contains(roleNames(listed), "Support Lead") {
		t.Fatal("created role not listed")
	}
	// Without description the object still has all seven fields.
	bare := decodeRole(t, f.call(http.MethodPost, "/api/v1/roles", `{"name":"Bare"}`))
	if bare.Description != "" {
		t.Fatalf("description = %q", bare.Description)
	}
}

func TestManagementCreateRoleIgnoresReadOnlyFields(t *testing.T) {
	f := newMgmtAdminFixture(t)
	response := f.call(http.MethodPost, "/api/v1/roles",
		`{"name":"Ignoring","id":"`+mgmtUID(5)+`","is_system":true,"permissions":["content.read","roles.manage"],`+
			`"created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z","unknown":1}`)
	requireAuthTestStatus(t, response, http.StatusCreated)
	role := decodeRole(t, response)
	if role.ID == mgmtUID(5) || role.IsSystem || len(role.Permissions) != 0 || strings.HasPrefix(role.CreatedAt, "2001") || strings.HasPrefix(role.UpdatedAt, "2001") {
		t.Fatalf("read-only fields were applied: %+v", role)
	}
}

func TestManagementCreateRoleValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		details    []apperror.FieldError
	}{
		{"missing name", `{}`, []apperror.FieldError{fe("name", "required")}},
		{"null name", `{"name":null}`, []apperror.FieldError{fe("name", "required")}},
		{"number name", `{"name":5}`, []apperror.FieldError{fe("name", "type")}},
		{"empty name", `{"name":""}`, []apperror.FieldError{fe("name", "min")}},
		{"blank name", `{"name":"  "}`, []apperror.FieldError{fe("name", "min")}},
		{"101 runes", `{"name":"` + strings.Repeat("é", 101) + `"}`, []apperror.FieldError{fe("name", "max")}},
		{"null description", `{"name":"x","description":null}`, []apperror.FieldError{fe("description", "required")}},
		{"number description", `{"name":"x","description":1}`, []apperror.FieldError{fe("description", "type")}},
		{"invalid JSON", `{`, nil},
		{"array body", `[]`, nil},
		{"null body", `null`, nil},
		{"two values", `{"name":"x"}{"name":"y"}`, nil},
		{"empty body", ``, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMgmtAdminFixture(t)
			before := f.db.snapshot()
			requireError(t, f.call(http.MethodPost, "/api/v1/roles", tc.body), http.StatusBadRequest, "VALIDATION_ERROR", tc.details...)
			requireNoChange(t, f, before)
		})
	}
	t.Run("100 runes accepted", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireAuthTestStatus(t, f.call(http.MethodPost, "/api/v1/roles", `{"name":"`+strings.Repeat("é", 100)+`"}`), http.StatusCreated)
	})
	t.Run("oversized body", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		body := `{"name":"x","description":"` + strings.Repeat("a", 1<<20) + `"}`
		requireError(t, f.call(http.MethodPost, "/api/v1/roles", body), http.StatusBadRequest, "VALIDATION_ERROR")
	})
}

func TestManagementCreateRoleNameConflicts(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	for _, name := range []string{"Support", "support", "  SUPPORT  ", "admin", "Admin", "EDITOR", "viewer", " Viewer "} {
		response := f.call(http.MethodPost, "/api/v1/roles", `{"name":"`+name+`"}`)
		requireError(t, response, http.StatusConflict, "CONFLICT")
	}
	requireNoChange(t, f, before)
}

func TestManagementPatchRole(t *testing.T) {
	f := newMgmtAdminFixture(t)
	f.db.addRole("Billing")
	before := f.db.roles[f.role]

	response := f.call(http.MethodPatch, mgmtRolePath(strings.ToUpper(f.role)), `{"description":"new text"}`)
	requireAuthTestStatus(t, response, http.StatusOK)
	requireAuthTestNoStore(t, response)
	role := decodeRole(t, response)
	if role.ID != f.role || role.Name != "Support" || role.Description != "new text" || !slices.Equal(role.Permissions, []string{"content.read"}) {
		t.Fatalf("role = %+v", role)
	}
	if !f.db.roles[f.role].UpdatedAt.After(before.UpdatedAt) {
		t.Fatal("updated_at not bumped")
	}
	role = decodeRole(t, f.call(http.MethodPatch, mgmtRolePath(f.role), `{"name":"  Helpdesk "}`))
	if role.Name != "Helpdesk" || role.Description != "new text" {
		t.Fatalf("role = %+v", role)
	}
	// Both fields, with read-only fields ignored.
	role = decodeRole(t, f.call(http.MethodPatch, mgmtRolePath(f.role),
		`{"name":"Both","description":"","id":"`+mgmtUID(5)+`","is_system":true,"permissions":["roles.read"],"created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z"}`))
	if role.ID != f.role || role.Name != "Both" || role.Description != "" || role.IsSystem ||
		!slices.Equal(role.Permissions, []string{"content.read"}) || strings.HasPrefix(role.CreatedAt, "2001") || strings.HasPrefix(role.UpdatedAt, "2001") {
		t.Fatalf("role = %+v", role)
	}
}

func TestManagementPatchRoleErrors(t *testing.T) {
	for _, tc := range []struct {
		name, id, body string
		status         int
		code           string
		details        []apperror.FieldError
	}{
		{"bad id before body", "nope", `{`, 400, "VALIDATION_ERROR", []apperror.FieldError{fe("id", "uuid")}},
		{"nothing sent", "", `{}`, 400, "VALIDATION_ERROR", nil},
		{"only read-only fields", "", `{"id":"x","is_system":true}`, 400, "VALIDATION_ERROR", nil},
		{"null name", "", `{"name":null}`, 400, "VALIDATION_ERROR", []apperror.FieldError{fe("name", "required")}},
		{"number description", "", `{"description":1}`, 400, "VALIDATION_ERROR", []apperror.FieldError{fe("description", "type")}},
		{"blank name", "", `{"name":" "}`, 400, "VALIDATION_ERROR", []apperror.FieldError{fe("name", "min")}},
		{"unknown role", mgmtUID(999), `{"name":"x"}`, 404, "NOT_FOUND", nil},
		{"duplicate name", "", `{"name":"BILLING"}`, 409, "CONFLICT", nil},
		{"reserved name", "", `{"name":"Viewer"}`, 409, "CONFLICT", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMgmtAdminFixture(t)
			f.db.addRole("Billing")
			id := tc.id
			if id == "" {
				id = f.role
			}
			before := f.db.snapshot()
			requireError(t, f.call(http.MethodPatch, mgmtRolePath(id), tc.body), tc.status, tc.code, tc.details...)
			requireNoChange(t, f, before)
		})
	}
}

func TestManagementSystemRolesAreImmutable(t *testing.T) {
	for _, id := range []string{mgmtAdminRole, mgmtEditorRole, mgmtViewerRole} {
		f := newMgmtAdminFixture(t)
		before := f.db.snapshot()
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPatch, mgmtRolePath(id), `{"description":"changed"}`},
			{http.MethodPatch, mgmtRolePath(id), `{"name":"renamed"}`},
			{http.MethodDelete, mgmtRolePath(id), ``},
			{http.MethodPut, mgmtRolePath(id) + "/permissions", `{"permissions":["content.read"]}`},
			{http.MethodPut, mgmtRolePath(id) + "/permissions", `{"permissions":[]}`},
		} {
			requireError(t, f.call(tc.method, tc.path, tc.body), http.StatusForbidden, "FORBIDDEN")
		}
		if f.db.writes != 0 {
			t.Fatalf("%d write calls reached the repository", f.db.writes)
		}
		requireNoChange(t, f, before)
	}
}

func TestManagementDeleteRole(t *testing.T) {
	f := newMgmtAdminFixture(t)
	used := f.db.addRole("Used")
	f.db.addUser(7, true, used)

	response := f.call(http.MethodDelete, mgmtRolePath(used), "")
	requireError(t, response, http.StatusConflict, "CONFLICT")
	if _, ok := f.db.roles[used]; !ok {
		t.Fatal("assigned role was deleted")
	}
	requireError(t, f.call(http.MethodDelete, mgmtRolePath(mgmtUID(999)), ""), http.StatusNotFound, "NOT_FOUND")
	requireError(t, f.call(http.MethodDelete, mgmtRolePath("nope"), ""), http.StatusBadRequest, "VALIDATION_ERROR", fe("id", "uuid"))

	response = f.call(http.MethodDelete, mgmtRolePath(strings.ToUpper(f.role)), "")
	requireAuthTestStatus(t, response, http.StatusNoContent)
	requireAuthTestNoStore(t, response)
	if response.Body.Len() != 0 {
		t.Fatalf("204 has a body: %q", response.Body.String())
	}
	if _, ok := f.db.roles[f.role]; ok {
		t.Fatal("role still exists")
	}
}

func TestManagementReplaceRolePermissions(t *testing.T) {
	f := newMgmtAdminFixture(t)
	response := f.call(http.MethodPut, mgmtRolePath(strings.ToUpper(f.role))+"/permissions",
		`{"permissions":["roles.read","content.update","content.create"],"name":"ignored"}`)
	requireAuthTestNoStore(t, response)
	requireAuthTestStatus(t, response, http.StatusOK)
	role := decodeRole(t, response)
	if role.ID != f.role || role.Name != "Support" || !slices.Equal(role.Permissions, []string{"content.create", "content.update", "roles.read"}) {
		t.Fatalf("role = %+v", role)
	}
	role = decodeRole(t, f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions", `{"permissions":[]}`))
	if role.Permissions == nil || len(role.Permissions) != 0 {
		t.Fatalf("empty list: %+v", role)
	}
}

// TestManagementReplaceRolePermissionsAcceptsTaxonomyManage: the manage
// permissions of taxonomy are ordinary catalog permissions; only roles.manage
// and users.roles.manage are refused for custom roles.
func TestManagementReplaceRolePermissionsAcceptsTaxonomyManage(t *testing.T) {
	f := newMgmtAdminFixture(t)
	response := f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions",
		`{"permissions":["tags.manage","categories.manage"]}`)
	requireAuthTestStatus(t, response, http.StatusOK)
	role := decodeRole(t, response)
	if !slices.Equal(role.Permissions, []string{"categories.manage", "tags.manage"}) {
		t.Fatalf("permissions = %v, want categories.manage and tags.manage", role.Permissions)
	}
}

func TestManagementReplaceRolePermissionsErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		details    []apperror.FieldError
	}{
		{"missing field", `{}`, []apperror.FieldError{fe("permissions", "required")}},
		{"null", `{"permissions":null}`, []apperror.FieldError{fe("permissions", "required")}},
		{"string instead of array", `{"permissions":"content.read"}`, []apperror.FieldError{fe("permissions", "type")}},
		{"object instead of array", `{"permissions":{}}`, []apperror.FieldError{fe("permissions", "type")}},
		{"number element", `{"permissions":["content.read",1]}`, []apperror.FieldError{fe("permissions", "type")}},
		{"null element", `{"permissions":[null]}`, []apperror.FieldError{fe("permissions", "type")}},
		{"duplicate", `{"permissions":["content.read","content.read"]}`, []apperror.FieldError{fe("permissions", "unique")}},
		{"outside catalog", `{"permissions":["content.read","content.purge"]}`, []apperror.FieldError{fe("permissions", "oneof")}},
		{"roles.manage", `{"permissions":["roles.manage"]}`, []apperror.FieldError{fe("permissions", "oneof")}},
		{"users.roles.manage", `{"permissions":["users.roles.manage","content.read"]}`, []apperror.FieldError{fe("permissions", "oneof")}},
		{"invalid JSON", `{"permissions":`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMgmtAdminFixture(t)
			before := f.db.snapshot()
			requireError(t, f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions", tc.body), http.StatusBadRequest, "VALIDATION_ERROR", tc.details...)
			requireNoChange(t, f, before)
		})
	}
	t.Run("bad id before body", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireError(t, f.call(http.MethodPut, mgmtRolePath("nope")+"/permissions", `{`), http.StatusBadRequest, "VALIDATION_ERROR", fe("id", "uuid"))
	})
	t.Run("unknown role", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireError(t, f.call(http.MethodPut, mgmtRolePath(mgmtUID(999))+"/permissions", `{"permissions":[]}`), http.StatusNotFound, "NOT_FOUND")
	})
	t.Run("validation wins over a missing role", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireError(t, f.call(http.MethodPut, mgmtRolePath(mgmtUID(999))+"/permissions", `{"permissions":["nope"]}`), http.StatusBadRequest, "VALIDATION_ERROR", fe("permissions", "oneof"))
	})
	t.Run("role the actor holds", func(t *testing.T) {
		var held string
		f := newMgmtFixture(t, func(db *mgmtDB) []string {
			held = db.addRole("Manager", "roles.manage", "roles.read", "content.read")
			return []string{held}
		})
		before := f.db.snapshot()
		requireError(t, f.call(http.MethodPut, mgmtRolePath(held)+"/permissions", `{"permissions":["roles.read","roles.manage"]}`), http.StatusBadRequest, "VALIDATION_ERROR", fe("permissions", "oneof"))
		requireError(t, f.call(http.MethodPut, mgmtRolePath(held)+"/permissions", `{"permissions":["roles.read"]}`), http.StatusForbidden, "FORBIDDEN")
		requireError(t, f.call(http.MethodPut, mgmtRolePath(held)+"/permissions", `{"permissions":[]}`), http.StatusForbidden, "FORBIDDEN")
		requireNoChange(t, f, before)
	})
}

func TestManagementGetUserRoles(t *testing.T) {
	f := newMgmtAdminFixture(t)
	target := f.db.addUser(9, true, mgmtViewerRole, f.role, mgmtAdminRole)
	response := f.call(http.MethodGet, mgmtUserRolesPath(strings.ToUpper(target)), "")
	requireAuthTestNoStore(t, response)
	roles := decodeRoles(t, response)
	if got, want := roleNames(roles), []string{"Support", "admin", "viewer"}; !slices.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	if !slices.Equal(roles[0].Permissions, []string{"content.read"}) || !slices.IsSorted(roles[1].Permissions) {
		t.Fatalf("permissions = %v / %v", roles[0].Permissions, roles[1].Permissions)
	}
	empty := f.call(http.MethodGet, mgmtUserRolesPath(f.user), "")
	requireAuthTestStatus(t, empty, http.StatusOK)
	if strings.TrimSpace(empty.Body.String()) != `{"data":[]}` {
		t.Fatalf("user without roles: %s", empty.Body.String())
	}
	requireError(t, f.call(http.MethodGet, mgmtUserRolesPath("nope"), ""), http.StatusBadRequest, "VALIDATION_ERROR", fe("id", "uuid"))
	requireError(t, f.call(http.MethodGet, mgmtUserRolesPath(mgmtUID(999)), ""), http.StatusNotFound, "NOT_FOUND")
}

func TestManagementReplaceUserRoles(t *testing.T) {
	f := newMgmtAdminFixture(t)
	body := `{"roles":["` + strings.ToUpper(f.role) + `","` + mgmtEditorRole + `"],"ignored":true}`
	response := f.call(http.MethodPut, mgmtUserRolesPath(strings.ToUpper(f.user)), body)
	requireAuthTestNoStore(t, response)
	put := decodeRoles(t, response)
	if got, want := roleNames(put), []string{"Support", "editor"}; !slices.Equal(got, want) {
		t.Fatalf("PUT roles = %v, want %v", got, want)
	}
	// GET returns exactly the same list.
	get := decodeRoles(t, f.call(http.MethodGet, mgmtUserRolesPath(f.user), ""))
	if !reflect.DeepEqual(put, get) {
		t.Fatalf("PUT %+v != GET %+v", put, get)
	}
	empty := f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":[]}`)
	requireAuthTestStatus(t, empty, http.StatusOK)
	if strings.TrimSpace(empty.Body.String()) != `{"data":[]}` {
		t.Fatalf("empty replace: %s", empty.Body.String())
	}
}

func TestManagementReplaceUserRolesErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		details    []apperror.FieldError
	}{
		{"missing field", `{}`, []apperror.FieldError{fe("roles", "required")}},
		{"null", `{"roles":null}`, []apperror.FieldError{fe("roles", "required")}},
		{"string instead of array", `{"roles":"x"}`, []apperror.FieldError{fe("roles", "type")}},
		{"number element", `{"roles":[1]}`, []apperror.FieldError{fe("roles", "type")}},
		{"null element", `{"roles":[null]}`, []apperror.FieldError{fe("roles", "type")}},
		{"bad format", `{"roles":["nope"]}`, []apperror.FieldError{fe("roles", "uuid")}},
		{"duplicate", `{"roles":["` + mgmtViewerRole + `","` + mgmtViewerRole + `"]}`, []apperror.FieldError{fe("roles", "unique")}},
		{"duplicate in another case", `{"roles":["` + mgmtViewerRole + `","` + strings.ToUpper(mgmtViewerRole) + `"]}`, []apperror.FieldError{fe("roles", "unique")}},
		{"unknown role", `{"roles":["` + mgmtViewerRole + `","` + mgmtUID(999) + `"]}`, []apperror.FieldError{fe("roles", "exists")}},
		{"invalid JSON", `{`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMgmtAdminFixture(t)
			f.db.userRoles[f.user][mgmtEditorRole] = true
			before := f.db.snapshot()
			requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(f.user), tc.body), http.StatusBadRequest, "VALIDATION_ERROR", tc.details...)
			requireNoChange(t, f, before)
		})
	}
	t.Run("bad user id before body", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath("nope"), `{`), http.StatusBadRequest, "VALIDATION_ERROR", fe("id", "uuid"))
	})
	t.Run("unknown user", func(t *testing.T) {
		f := newMgmtAdminFixture(t)
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(mgmtUID(999)), `{"roles":[]}`), http.StatusNotFound, "NOT_FOUND")
	})
}

func TestManagementCannotChangeOwnRoles(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	for _, body := range []string{`{"roles":["` + mgmtAdminRole + `"]}`, `{"roles":[]}`, `{"roles":["` + mgmtViewerRole + `"]}`} {
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(mgmtActorID), body), http.StatusForbidden, "FORBIDDEN")
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(strings.ToUpper(mgmtActorID)), body), http.StatusForbidden, "FORBIDDEN")
	}
	if len(f.db.calls) != 0 {
		t.Fatalf("self change reached the repository: %v", f.db.calls)
	}
	requireNoChange(t, f, before)
	requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(mgmtActorID), `{"roles":["nope"]}`), http.StatusBadRequest, "VALIDATION_ERROR", fe("roles", "uuid"))
}

func TestManagementAssigningAdminNeedsBothPermissions(t *testing.T) {
	adminBody := `{"roles":["` + mgmtAdminRole + `"]}`
	for _, tc := range []struct {
		name  string
		perms []string
		want  int
	}{
		{"both", []string{"roles.manage", "users.roles.manage"}, http.StatusOK},
		{"only users.roles.manage", []string{"users.roles.manage"}, http.StatusForbidden},
		{"only roles.manage", []string{"roles.manage", "users.roles.read"}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", tc.perms...)} })
			before := f.db.snapshot()
			response := f.call(http.MethodPut, mgmtUserRolesPath(f.user), adminBody)
			requireAuthTestStatus(t, response, tc.want)
			if tc.want == http.StatusForbidden {
				requireError(t, response, http.StatusForbidden, "FORBIDDEN")
				requireNoChange(t, f, before)
			} else if !f.db.userRoles[f.user][mgmtAdminRole] {
				t.Fatal("admin role not assigned")
			}
		})
	}
	t.Run("other roles need only users.roles.manage", func(t *testing.T) {
		f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", "users.roles.manage")} })
		requireAuthTestStatus(t, f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["`+mgmtEditorRole+`"]}`), http.StatusOK)
	})
}

func TestManagementLastAdminProtection(t *testing.T) {
	t.Run("removing the last active admin is 409 and nothing changes", func(t *testing.T) {
		f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", "users.roles.manage")} })
		delete(f.db.userRoles[f.otherID], mgmtAdminRole)
		sole := f.db.addUser(8, true, mgmtAdminRole)
		before := f.db.snapshot()
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(sole), `{"roles":[]}`), http.StatusConflict, "CONFLICT")
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(sole), `{"roles":["`+mgmtViewerRole+`"]}`), http.StatusConflict, "CONFLICT")
		requireNoChange(t, f, before)
	})
	t.Run("an inactive admin does not count", func(t *testing.T) {
		f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", "users.roles.manage")} })
		delete(f.db.userRoles[f.otherID], mgmtAdminRole)
		f.db.addUser(8, false, mgmtAdminRole)
		active := f.db.addUser(9, true, mgmtAdminRole)
		requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(active), `{"roles":[]}`), http.StatusConflict, "CONFLICT")
	})
	t.Run("another active admin allows the removal", func(t *testing.T) {
		f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", "users.roles.manage")} })
		extra := f.db.addUser(8, true, mgmtAdminRole)
		requireAuthTestStatus(t, f.call(http.MethodPut, mgmtUserRolesPath(extra), `{"roles":[]}`), http.StatusOK)
	})
}

func TestManagementAdminMappingNeverChanges(t *testing.T) {
	f := newMgmtAdminFixture(t)
	want := slices.Clone(f.db.roles[mgmtAdminRole].Permissions)
	for _, tc := range mgmtRoutes {
		f.call(tc.method, f.path(tc), tc.body)
	}
	f.call(http.MethodPut, mgmtRolePath(mgmtAdminRole)+"/permissions", `{"permissions":[]}`)
	f.call(http.MethodPut, mgmtUserRolesPath(f.otherID), `{"roles":[]}`)
	if got := f.db.roles[mgmtAdminRole].Permissions; !slices.Equal(got, want) {
		t.Fatalf("admin permissions = %v, want %v", got, want)
	}
}

// TestManagementSuccessStatusesAndEnvelope pins status and body shape per endpoint.
func TestManagementSuccessStatusesAndEnvelope(t *testing.T) {
	for _, r := range mgmtRoutes {
		t.Run(r.name, func(t *testing.T) {
			f := newMgmtAdminFixture(t)
			response := f.call(r.method, f.path(r), r.body)
			requireAuthTestStatus(t, response, r.ok)
			if r.ok == http.StatusNoContent {
				if response.Body.Len() != 0 {
					t.Fatalf("204 has a body: %q", response.Body.String())
				}
				return
			}
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || len(envelope) != 1 || envelope["data"] == nil {
				t.Fatalf("body is not exactly {data}: %s", response.Body.String())
			}
		})
	}
}

func TestManagementInternalErrorsAreSanitized(t *testing.T) {
	f := newMgmtAdminFixture(t)
	f.db.catalogMissing = true
	response := f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions", `{"permissions":["content.read"]}`)
	requireError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
	if strings.Contains(response.Body.String(), "catalog") || strings.Contains(response.Body.String(), "management") {
		t.Fatalf("internal detail leaked: %s", response.Body.String())
	}
	if !slices.Equal(f.db.roles[f.role].Permissions, []string{"content.read"}) {
		t.Fatal("permissions changed by a failed replace")
	}
}

func TestManagementNoRoleOrUserListingRoutes(t *testing.T) {
	f := newMgmtAdminFixture(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/roles/" + f.role},
		{http.MethodGet, "/api/v1/roles/" + f.role + "/permissions"},
		{http.MethodGet, "/api/v1/users"},
		{http.MethodPost, "/api/v1/users"},
	} {
		got := f.call(tc.method, tc.path, "{}")
		if got.Code != http.StatusNotFound && got.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s = %d, want 404 or 405", tc.method, tc.path, got.Code)
		}
	}
}
