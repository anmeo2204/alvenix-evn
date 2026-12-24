package identityhttp

import (
	"context"
	"encoding/json"
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"slices"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"

	"github.com/gin-gonic/gin"
)

// Mutable handwritten repository; developer semantics mirror the live checker.
type permissionRepo struct {
	roles    []string
	mappings map[string][]rbac.Permission
	failAt   rbac.Permission
}

func (r *permissionRepo) UserHasPermission(_ context.Context, user string, p rbac.Permission) (bool, error) {
	if user != "test-user" {
		return false, errors.New("unexpected user")
	}
	if p == r.failAt {
		return false, errors.New("SQL-secret")
	}
	for _, role := range r.roles {
		if strings.EqualFold(role, rbac.RoleDeveloper) || slices.Contains(r.mappings[role], p) {
			return true, nil
		}
	}
	return false, nil
}
func TestMeEffectivePermissionsLiveParity(t *testing.T) {
	f := setup(t, false)
	repo := &permissionRepo{mappings: map[string][]rbac.Permission{
		"custom":  {rbac.RolesRead, rbac.ContentRead, "outside.catalog"},
		"overlap": {rbac.ContentRead, rbac.MediaRead},
	}}
	for _, role := range rbactest.Roles() {
		repo.mappings[role.Name] = role.Permissions
	}
	authz := rbac.NewAuthorizationService(repo)
	f.handler.permissions = authz
	for _, def := range rbac.Catalog() {
		f.router.GET("/check/"+string(def.Name), f.handler.Auth(), rbachttp.RequirePermission(authz, def.Name), func(c *gin.Context) { c.Status(204) })
	}
	cookie, csrf := f.login(t)
	for _, roles := range [][]string{nil, {"empty"}, {"custom", "overlap"}, {"admin"}, {"editor"}, {"viewer"}, {"developer"}, {"Developer"}, {"DEVELOPER"}, {"admin", "custom"}, nil} {
		repo.roles = roles
		response := f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1")
		requireStatus(t, response, 200)
		var body struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Data) != 4 || body.Data["is_developer"] == nil || body.Data["user"] == nil || string(body.Data["csrf_token"]) != `"`+csrf+`"` {
			t.Fatal("me shape changed")
		}
		var got []string
		if err := json.Unmarshal(body.Data["permissions"], &got); err != nil || got == nil {
			t.Fatal("permissions must be an array")
		}
		want := []string{}
		for _, def := range rbac.Catalog() {
			allowed, err := authz.HasPermission(context.Background(), "test-user", def.Name)
			if err != nil {
				t.Fatal("unexpected checker error")
			}
			if allowed {
				want = append(want, string(def.Name))
			}
			status := 403
			if allowed {
				status = 204
			}
			requireStatus(t, f.request("GET", "/check/"+string(def.Name), "", "", "", cookie, "192.0.2.1"), status)
		}
		if !slices.Equal(got, want) {
			t.Fatal("snapshot differs from ordered live checks")
		}
	}
	// Replace role permissions without changing the session.
	repo.roles = []string{"custom"}
	repo.mappings["custom"] = []rbac.Permission{rbac.ContentCreate}
	response := f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1")
	requireStatus(t, response, 200)
	if !strings.Contains(response.Body.String(), `"permissions":["content.create"]`) {
		t.Fatal("mapping replacement was not live")
	}
	requireStatus(t, f.request("GET", "/check/content.read", "", "", "", cookie, "192.0.2.1"), 403)
	requireStatus(t, f.request("GET", "/check/content.create", "", "", "", cookie, "192.0.2.1"), 204)
	// Failure occurs after the first granted permission: no partial success.
	repo.mappings["custom"] = []rbac.Permission{rbac.ContentRead}
	repo.failAt = rbac.ContentCreate
	if got, err := authz.EffectivePermissions(context.Background(), "test-user"); err == nil || got != nil {
		t.Fatal("failed later check must discard earlier grants")
	}
	response = f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1")
	requireStatus(t, response, 500)
	if strings.Contains(response.Body.String(), `"data"`) || !strings.Contains(response.Body.String(), "Internal server error") {
		t.Fatal("failure envelope mismatch")
	}
	f.handler.permissions = nil
	requireStatus(t, f.request("GET", "/api/v1/auth/me", "", "", "", cookie, "192.0.2.1"), 500)
}

// Explicit empty provider for identity-only fixtures.
type emptyPermissions struct{}

func (emptyPermissions) EffectivePermissions(context.Context, string) ([]string, error) {
	return []string{}, nil
}
