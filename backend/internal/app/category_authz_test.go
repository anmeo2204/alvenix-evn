package app

import (
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// call sends the route as the logged-in user, using id in place of {id}.
func (f catFixture) call(r catRoute, id string) *httptest.ResponseRecorder {
	return f.as(r.method, r.at(id), r.body)
}

// TestCategorySystemRoleMatrix uses the real rbac.SystemRoles mapping through
// the fake checker. Expected status per route in catRoutes order.
func TestCategorySystemRoleMatrix(t *testing.T) {
	const f = http.StatusForbidden
	for _, tc := range []struct {
		role string
		want [6]int
	}{
		{rbactest.Admin, [6]int{200, 200, 200, 201, 200, 204}},
		{rbactest.Editor, [6]int{200, 200, 200, 201, 200, 204}},
		{rbactest.Viewer, [6]int{200, 200, 200, f, f, f}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			for i, r := range catRoutes {
				// A fresh session per route keeps the DELETE result independent.
				s := newCatFixture(t, authTestSystemRole(t, tc.role))
				response := s.call(r, catChildID)
				requireAuthTestStatus(t, response, tc.want[i])
				requireAuthTestNoStore(t, response)
				if tc.want[i] == f {
					requireCatError(t, response, f, "FORBIDDEN")
					requireCatsUnchanged(t, s)
				}
			}
		})
	}
}

// TestCategoryViewerWritesLeaveDataAlone checks every write of a viewer, also
// with bodies that would otherwise succeed, against a repository snapshot.
func TestCategoryViewerWritesLeaveDataAlone(t *testing.T) {
	s := newCatFixture(t, authTestSystemRole(t, rbactest.Viewer))
	for _, r := range catRoutes {
		if r.write() {
			requireCatError(t, s.call(r, catChildID), http.StatusForbidden, "FORBIDDEN")
		}
	}
	requireCatsUnchanged(t, s)
	response := s.as(http.MethodGet, catBase+"/"+catChildID, "")
	requireAuthTestStatus(t, response, http.StatusOK)
}

// TestCategoryUserWithoutRolesIsForbidden: a valid session without any role
// gets 403 on every route, also for malformed and unknown ids, because
// authorization runs before ID validation. With the permission the same ids give
// 400 and 404.
func TestCategoryUserWithoutRolesIsForbidden(t *testing.T) {
	none := newCatFixture(t)
	for _, r := range catRoutes {
		t.Run(r.name, func(t *testing.T) {
			requireCatError(t, none.call(r, catChildID), http.StatusForbidden, "FORBIDDEN")
		})
	}
	requireCatsUnchanged(t, none)

	admin := newCatAdminFixture(t)
	for _, r := range catRoutes {
		if !strings.Contains(r.path, "{id}") {
			continue
		}
		for id, want := range map[string]int{catMalformed: http.StatusBadRequest, catUnknownID: http.StatusNotFound} {
			t.Run(r.name+" id "+id, func(t *testing.T) {
				requireCatError(t, none.call(r, id), http.StatusForbidden, "FORBIDDEN")
				response := admin.call(r, id)
				requireAuthTestStatus(t, response, want)
				requireAuthTestNoStore(t, response)
			})
		}
	}
}

// TestCategoryEachRouteRequiresItsPermission: every permission but the
// required one is 403 and changes nothing; the required one alone is enough.
func TestCategoryEachRouteRequiresItsPermission(t *testing.T) {
	for _, r := range catRoutes {
		t.Run(r.name+" requires "+string(r.perm), func(t *testing.T) {
			denied := newCatFixture(t, authzRole("everything-else", permissionsExcept(r.perm)...))
			requireCatError(t, denied.call(r, catChildID), http.StatusForbidden, "FORBIDDEN")
			requireCatsUnchanged(t, denied)

			allowed := newCatFixture(t, authzRole("only-"+string(r.perm), r.perm))
			response := allowed.call(r, catChildID)
			requireAuthTestStatus(t, response, r.ok)
			requireAuthTestNoStore(t, response)
		})
	}
}

// TestCategoryAuthorizerFailureIs500: a failing authorizer fails closed with a
// generic 500 on all six routes and nothing reaches the repository.
func TestCategoryAuthorizerFailureIs500(t *testing.T) {
	s := newCatAdminFixture(t)
	s.checker.err = errors.New("pq: password authentication failed for user secret-user")
	for _, r := range catRoutes {
		t.Run(r.name, func(t *testing.T) {
			response := s.call(r, catChildID)
			requireCatError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(response.Body.String(), "secret-user") {
				t.Fatalf("detail leaked: %s", response.Body.String())
			}
		})
	}
	requireCatsUnchanged(t, s)
}
