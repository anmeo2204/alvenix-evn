package app

import (
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"strings"
	"testing"
)

// TestTagSystemRoleMatrix uses the real rbac.SystemRoles mapping through the
// fake checker. Expected status per route in tagRoutes order.
func TestTagSystemRoleMatrix(t *testing.T) {
	const f = http.StatusForbidden
	for _, tc := range []struct {
		role string
		want [5]int
	}{
		{rbactest.Admin, [5]int{200, 200, 201, 200, 204}},
		{rbactest.Editor, [5]int{200, 200, 201, 200, 204}},
		{rbactest.Viewer, [5]int{200, 200, f, f, f}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			for i, r := range tagRoutes {
				// A fresh session per route keeps the DELETE result independent.
				s := newTagFixture(t, authTestSystemRole(t, tc.role))
				response := s.call(r, tagRustID)
				requireAuthTestStatus(t, response, tc.want[i])
				requireAuthTestNoStore(t, response)
				if tc.want[i] == f {
					requireTagError(t, response, f, "FORBIDDEN")
					requireTagsUnchanged(t, s)
				}
			}
		})
	}
}

// TestTagViewerWritesLeaveDataAlone checks every write of a viewer against a
// repository snapshot.
func TestTagViewerWritesLeaveDataAlone(t *testing.T) {
	s := newTagFixture(t, authTestSystemRole(t, rbactest.Viewer))
	for _, r := range tagRoutes {
		if r.write() {
			requireTagError(t, s.call(r, tagRustID), http.StatusForbidden, "FORBIDDEN")
		}
	}
	requireTagsUnchanged(t, s)
	requireAuthTestStatus(t, s.as(http.MethodGet, tagBase+"/"+tagRustID, ""), http.StatusOK)
}

// TestTagUserWithoutRolesIsForbidden: a valid session without any role gets
// 403 on every route, also for malformed and unknown ids, because
// authorization runs before ID validation. With the permission the same ids
// give 400 and 404.
func TestTagUserWithoutRolesIsForbidden(t *testing.T) {
	none := newTagFixture(t)
	for _, r := range tagRoutes {
		t.Run(r.name, func(t *testing.T) {
			requireTagError(t, none.call(r, tagRustID), http.StatusForbidden, "FORBIDDEN")
		})
	}
	requireTagsUnchanged(t, none)

	admin := newTagAdminFixture(t)
	for _, r := range tagRoutes {
		if !strings.Contains(r.path, "{id}") {
			continue
		}
		for id, want := range map[string]int{tagMalformed: http.StatusBadRequest, tagUnknownID: http.StatusNotFound} {
			t.Run(r.name+" id "+id, func(t *testing.T) {
				requireTagError(t, none.call(r, id), http.StatusForbidden, "FORBIDDEN")
				response := admin.call(r, id)
				requireAuthTestStatus(t, response, want)
				requireAuthTestNoStore(t, response)
			})
		}
	}
	requireTagsUnchanged(t, none)
}

// TestTagEachRouteRequiresItsPermission: every permission but the required one
// is 403 and changes nothing; the required one alone is enough. The category
// permissions do not open the tag routes.
func TestTagEachRouteRequiresItsPermission(t *testing.T) {
	for _, r := range tagRoutes {
		t.Run(r.name+" requires "+string(r.perm), func(t *testing.T) {
			denied := newTagFixture(t, authzRole("everything-else", permissionsExcept(r.perm)...))
			requireTagError(t, denied.call(r, tagRustID), http.StatusForbidden, "FORBIDDEN")
			requireTagsUnchanged(t, denied)

			allowed := newTagFixture(t, authzRole("only-"+string(r.perm), r.perm))
			response := allowed.call(r, tagRustID)
			requireAuthTestStatus(t, response, r.ok)
			requireAuthTestNoStore(t, response)
		})
	}
}

// TestTagAuthorizerFailureIs500: a failing authorizer fails closed with a
// generic 500 on all five routes and nothing reaches the repository.
func TestTagAuthorizerFailureIs500(t *testing.T) {
	s := newTagAdminFixture(t)
	s.checker.err = errors.New("pq: password authentication failed for user secret-user")
	for _, r := range tagRoutes {
		t.Run(r.name, func(t *testing.T) {
			response := s.call(r, tagRustID)
			requireTagError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(response.Body.String(), "secret-user") {
				t.Fatalf("detail leaked: %s", response.Body.String())
			}
		})
	}
	requireTagsUnchanged(t, s)
}
