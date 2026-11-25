package app

import (
	"context"
	"testing"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/administrationhttp"
	"golang-core/backend/internal/modules/rbac"
)

type directoryRepo struct{}

func (directoryRepo) ListUsers(_ context.Context, q identity.UserQuery) (identity.UserPage, error) {
	return identity.UserPage{Items: []identity.AdministrationUser{}, Pagination: identity.UserPagination{Page: q.Page, PerPage: q.PerPage}}, nil
}
func (directoryRepo) AdministrationUser(context.Context, string) (identity.AdministrationUser, error) {
	return identity.AdministrationUser{}, identity.ErrNotFound
}
func (directoryRepo) InAdministrationTx(context.Context, string, []string, func(identity.AdministrationTx) error) error {
	panic("unauthorized mutation reached repository")
}
func TestUserDirectoryDoesNotImplyAssignmentRead(t *testing.T) {
	f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("directory-reader", "users.read")} })
	auth := mgmtAuth()
	administrationhttp.New(identity.NewAdministrationService(directoryRepo{}), auth.Auth(), auth.CSRF(), rbac.NewAuthorizationService(f.mcheck)).Register(f.router.Group("/api/v1"))
	response := f.call("GET", "/api/v1/users", "")
	requireAuthTestStatus(t, response, 200)
	if response.Body.String() != `{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}` {
		t.Fatalf("directory=%s", response.Body.String())
	}
	response = f.call("GET", "/api/v1/users/"+f.user+"/roles", "")
	requireAuthTestStatus(t, response, 403)
	for _, path := range []string{"/api/v1/users", "/api/v1/users/not-id/password", "/api/v1/users/not-id/sessions"} {
		method := "POST"
		if path != "/api/v1/users" {
			method = "PUT"
			if path == "/api/v1/users/not-id/sessions" {
				method = "DELETE"
			}
		}
		response = f.call(method, path, "{")
		requireAuthTestStatus(t, response, 403)
	}
}
