package app

import (
	"context"
	"encoding/json"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/rbac"
)

const (
	authzUnknownID   = "99999999-9999-4999-8999-999999999999"
	authzMalformedID = "not-a-uuid"
)

// authzRoute is one Content route with the permission it requires and the
// status a permitted user gets for an existing entry.
type authzRoute struct {
	name, method, path, body string
	perm                     rbac.Permission
	ok                       int
}

func (r authzRoute) write() bool { return r.method != http.MethodGet }

var authzRoutes = []authzRoute{
	{"GET list", http.MethodGet, "/api/v1/contents", "", rbac.ContentList, http.StatusOK},
	{"GET by id", http.MethodGet, "/api/v1/contents/{id}", "", rbac.ContentRead, http.StatusOK},
	{"POST", http.MethodPost, "/api/v1/contents", `{"title":"Second","slug":"second"}`, rbac.ContentCreate, http.StatusCreated},
	{"PATCH", http.MethodPatch, "/api/v1/contents/{id}", authTestPatchBody, rbac.ContentUpdate, http.StatusOK},
	{"DELETE", http.MethodDelete, "/api/v1/contents/{id}", "", rbac.ContentDelete, http.StatusNoContent},
}

// authzSession is a logged-in fixture holding one existing entry.
type authzSession struct {
	authTestFixture
	cookie  *http.Cookie
	token   string
	created authTestContent
}

// newAuthzSession logs in a user holding exactly roles and seeds one entry
// straight into the repository, so seeding needs no permission.
func newAuthzSession(t *testing.T, roles ...authTestRole) authzSession {
	t.Helper()
	f := newAuthTestFixture(t, roles...)
	cookie, token := f.login(t)
	c, err := f.repo.Create(context.Background(), content.Content{Title: "Hello", Slug: "hello", Body: "World", Status: content.StatusDraft})
	if err != nil {
		t.Fatal(err)
	}
	created := authTestContent{ID: c.ID, Title: c.Title, Slug: c.Slug, Body: c.Body, Status: string(c.Status)}
	return authzSession{authTestFixture: f, cookie: cookie, token: token, created: created}
}

// call sends the route as the logged-in user with valid CSRF and Origin, using
// id in place of {id}.
func (s authzSession) call(r authzRoute, id string) *httptest.ResponseRecorder {
	headers := map[string]string{}
	if r.write() {
		headers = map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": s.token, "Content-Type": "application/json"}
	}
	return s.do(r.method, strings.ReplaceAll(r.path, "{id}", id), r.body, s.cookie, headers)
}

// requireForbidden checks the 403 FORBIDDEN envelope with request_id and no-store.
func requireForbidden(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	requireAuthTestError(t, response, http.StatusForbidden, "FORBIDDEN")
	requireAuthTestNoStore(t, response)
	var body struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.RequestID == "" {
		t.Fatalf("403 without request_id: %s", response.Body.String())
	}
}

// requireEntryUntouched checks that the seeded entry is unchanged and nothing
// else was written.
func requireEntryUntouched(t *testing.T, s authzSession) {
	t.Helper()
	if len(s.repo.items) != 1 {
		t.Fatalf("repository has %d entries, want 1", len(s.repo.items))
	}
	requireUntouched(t, s.authTestFixture, s.created)
}

// authzRole builds a custom role with the given permissions.
func authzRole(name string, perms ...rbac.Permission) authTestRole {
	return authTestRole{Name: name, Permissions: perms}
}

// permissionsExcept lists the whole catalog but one permission.
func permissionsExcept(skip rbac.Permission) []rbac.Permission {
	var out []rbac.Permission
	for _, d := range rbac.Catalog() {
		if d.Name != skip {
			out = append(out, d.Name)
		}
	}
	return out
}

// TestContentEachRouteRequiresItsPermission covers GET, POST, PATCH and DELETE:
// every other permission without the required one is 403 and changes nothing;
// only the required permission is enough.
func TestContentEachRouteRequiresItsPermission(t *testing.T) {
	for _, r := range authzRoutes {
		t.Run(r.name+" requires "+string(r.perm), func(t *testing.T) {
			denied := newAuthzSession(t, authzRole("everything-else", permissionsExcept(r.perm)...))
			requireForbidden(t, denied.call(r, denied.created.ID))
			requireEntryUntouched(t, denied)

			allowed := newAuthzSession(t, authzRole("only-"+string(r.perm), r.perm))
			response := allowed.call(r, allowed.created.ID)
			requireAuthTestStatus(t, response, r.ok)
			requireAuthTestNoStore(t, response)
		})
	}
}

func TestContentDeniedWriteLeavesRecordsAlone(t *testing.T) {
	create := newAuthzSession(t, authzRole("no-create", permissionsExcept(rbac.ContentCreate)...))
	requireForbidden(t, create.call(authzRoutes[2], ""))
	requireEntryUntouched(t, create)

	update := newAuthzSession(t, authzRole("no-update", permissionsExcept(rbac.ContentUpdate)...))
	requireForbidden(t, update.call(authzRoutes[3], update.created.ID))
	requireEntryUntouched(t, update)

	del := newAuthzSession(t, authzRole("no-delete", permissionsExcept(rbac.ContentDelete)...))
	requireForbidden(t, del.call(authzRoutes[4], del.created.ID))
	requireEntryUntouched(t, del)
	if got := del.do(http.MethodGet, "/api/v1/contents/"+del.created.ID, "", del.cookie, nil); got.Code != http.StatusOK {
		t.Fatalf("record not kept after denied DELETE: %d", got.Code)
	}
}

// TestContentUserWithoutRolesIsForbidden: a valid session without any role gets
// 403 on every route, also for malformed and unknown ids, because authorization
// runs before ID validation. With the permission the same ids give 400 and 404.
func TestContentUserWithoutRolesIsForbidden(t *testing.T) {
	none := newAuthzSession(t)
	for _, r := range authzRoutes {
		t.Run(r.name, func(t *testing.T) {
			requireForbidden(t, none.call(r, none.created.ID))
		})
	}
	requireEntryUntouched(t, none)

	withPermission := map[rbac.Permission]authzSession{}
	for _, r := range authzRoutes {
		if !strings.Contains(r.path, "{id}") {
			continue
		}
		for id, want := range map[string]int{authzMalformedID: http.StatusBadRequest, authzUnknownID: http.StatusNotFound} {
			t.Run(r.name+" id "+id, func(t *testing.T) {
				requireForbidden(t, none.call(r, id))
				s, ok := withPermission[r.perm]
				if !ok {
					s = newAuthzSession(t, authzRole("only-"+string(r.perm), r.perm))
					withPermission[r.perm] = s
				}
				requireAuthTestStatus(t, s.call(r, id), want)
			})
		}
	}
}

// TestContentSystemRoleMatrix uses the real rbac.SystemRoles mapping through
// the fake checker. Expected status per route in authzRoutes order.
func TestContentSystemRoleMatrix(t *testing.T) {
	const f = http.StatusForbidden
	for _, tc := range []struct {
		role string
		want [5]int
	}{
		{rbactest.Admin, [5]int{200, 200, 201, 200, 204}},
		{rbactest.Editor, [5]int{200, 200, 201, 200, f}},
		{rbactest.Viewer, [5]int{200, 200, f, f, f}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			for i, r := range authzRoutes {
				// A fresh session per route keeps the DELETE result independent.
				s := newAuthzSession(t, authTestSystemRole(t, tc.role))
				response := s.call(r, s.created.ID)
				requireAuthTestStatus(t, response, tc.want[i])
				requireAuthTestNoStore(t, response)
				if tc.want[i] == f {
					requireForbidden(t, response)
					requireEntryUntouched(t, s)
				}
			}
		})
	}
}

// TestContentAdminNameIsNotABypass: a role called admin without a mapping
// gets nothing, in any letter case.
func TestContentAdminNameIsNotABypass(t *testing.T) {
	for _, name := range []string{"admin", "Admin", "ADMIN"} {
		s := newAuthzSession(t, authzRole(name))
		for _, r := range authzRoutes {
			requireForbidden(t, s.call(r, s.created.ID))
		}
		requireEntryUntouched(t, s)
	}
}

// TestContentSystemAdminHoldsContentPermissionsByMapping ties the admin matrix
// to the code mapping: the standard content permissions are in the system role.
func TestContentSystemAdminHoldsContentPermissionsByMapping(t *testing.T) {
	admin := authTestSystemRole(t, rbactest.Admin)
	for _, p := range []rbac.Permission{rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete, rbac.ContentRestore, rbac.ContentPurge} {
		if !slices.Contains(admin.Permissions, p) {
			t.Fatalf("system admin role lacks %s", p)
		}
	}
}

// TestContentMultiRoleUnion: viewer plus a custom role granting only
// content.delete reads and deletes, but neither creates nor updates.
func TestContentMultiRoleUnion(t *testing.T) {
	roles := []authTestRole{authTestSystemRole(t, rbactest.Viewer), authzRole("deleter", rbac.ContentDelete)}
	for i, want := range []int{200, 200, http.StatusForbidden, http.StatusForbidden, http.StatusNoContent} {
		s := newAuthzSession(t, roles...)
		response := s.call(authzRoutes[i], s.created.ID)
		requireAuthTestStatus(t, response, want)
		if want == http.StatusForbidden {
			requireForbidden(t, response)
			requireEntryUntouched(t, s)
		}
	}
}
