package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"

	"github.com/gin-gonic/gin"
)

// Requires the dedicated loopback golang_core_test server/account/port and
// schema CREATE rights. No server is started; all mutations stay in its random schema.
func TestEffectivePermissionsPostgresHTTPParityAndLiveChanges(t *testing.T) {
	e := e2eSetup(t)
	user := e.newUser(t, "permissions@example.test")
	e.bootstrapAdmin(t, user.email)
	authz := rbac.NewAuthorizationService(e.rbacRepo)
	auth := identityhttp.New(e.identity, e2eOrigin, false, authz)
	for _, def := range rbac.Catalog() {
		e.router.(*gin.Engine).GET("/api/v1/probe/"+string(def.Name), auth.Auth(), rbachttp.RequirePermission(authz, def.Name), func(c *gin.Context) { c.Status(204) })
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(e.ctx, sql, args...); err != nil {
			t.Fatal("test mapping mutation failed")
		}
	}
	exec(`INSERT INTO roles(name) VALUES ('empty'), ('custom'), ('overlap'), ('Administrator'), ('Developer')`)
	exec(`INSERT INTO permissions(name) VALUES ('outside.catalog')`)
	exec(`INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r CROSS JOIN permissions p WHERE (r.name='custom' AND p.name IN ('content.read','roles.read','outside.catalog')) OR (r.name='overlap' AND p.name IN ('content.read','media.read'))`)
	session := e.login(t, user) // This same session survives every mapping change below.
	check := func() {
		t.Helper()
		var data struct {
			User        struct{ ID string }
			CSRF        string   `json:"csrf_token"`
			Permissions []string `json:"permissions"`
		}
		e.do(session, http.MethodGet, "/auth/me", nil).want(t, 200).data(t, &data)
		if data.User.ID != user.id || data.CSRF != session.csrf || data.Permissions == nil {
			t.Fatal("me contract mismatch")
		}
		want := []string{}
		for _, def := range rbac.Catalog() {
			allowed, err := authz.HasPermission(e.ctx, user.id, def.Name)
			if err != nil {
				t.Fatal("permission check failed")
			}
			status := 403
			if allowed {
				status = 204
				want = append(want, string(def.Name))
			}
			e.do(session, http.MethodGet, "/probe/"+string(def.Name), nil).want(t, status)
		}
		if !slices.Equal(data.Permissions, want) {
			t.Fatal("snapshot/catalog/middleware parity mismatch")
		}
	}
	for _, roles := range [][]string{nil, {"empty"}, {"custom", "overlap"}, {"admin"}, {"editor"}, {"viewer"}, {"Administrator"}, {"Developer"}, nil} {
		exec(`DELETE FROM user_roles WHERE user_id=$1`, user.id)
		exec(`INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE name=ANY($2::text[])`, user.id, roles)
		check()
	}
	// A system admin role without mappings has no name-based bypass.
	exec(`DELETE FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE name='admin')`)
	exec(`INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE name='admin'`, user.id)
	check()
	exec(`DELETE FROM user_roles WHERE user_id=$1`, user.id)
	for _, name := range []string{"developer", "DEVELOPER", "DeVeLoPeR"} {
		exec(`UPDATE roles SET name=$1 WHERE lower(name)='developer'`, name)
		exec(`INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE lower(name)='developer' ON CONFLICT DO NOTHING`, user.id)
		check()
	}
	exec(`DELETE FROM user_roles WHERE user_id=$1`, user.id)
	check()
	exec(`INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE name='custom'`, user.id)
	check()
	for _, names := range [][]string{{"content.create"}, {"content.read", "roles.read"}, {}} {
		exec(`DELETE FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE name='custom')`)
		exec(`INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r CROSS JOIN permissions p WHERE r.name='custom' AND p.name=ANY($1::text[])`, names)
		check()
	}
	e.do(nil, http.MethodGet, "/auth/me", nil).want(t, 401)
	e.do(session, http.MethodGet, "/auth/me", nil, e2eCookieValue("invalid")).want(t, 401)
	// Real repository failures must return sanitized server envelopes.
	exec(`ALTER TABLE role_permissions RENAME TO unavailable_role_permissions`)
	requirePermissionServerError(t, e.do(session, http.MethodGet, "/auth/me", nil))
	requirePermissionServerError(t, e.do(session, http.MethodGet, "/probe/content.read", nil))
	exec(`ALTER TABLE unavailable_role_permissions RENAME TO role_permissions`)
	check()
	exec(`ALTER TABLE sessions RENAME TO unavailable_sessions`)
	requirePermissionServerError(t, e.do(session, http.MethodGet, "/auth/me", nil))
	exec(`ALTER TABLE unavailable_sessions RENAME TO sessions`)
	exec(`UPDATE sessions SET expires_at=now()-interval '1 second', created_at=now()-interval '2 seconds' WHERE user_id=$1`, user.id)
	e.do(session, http.MethodGet, "/auth/me", nil).want(t, 401)
	e.do(session, http.MethodGet, "/probe/content.read", nil).want(t, 401)
}
func requirePermissionServerError(t *testing.T, r e2eResp) {
	t.Helper()
	r.want(t, 500)
	var body struct {
		Data  json.RawMessage
		Error struct{ Code, Message string }
	}
	if json.Unmarshal(r.body, &body) != nil || body.Data != nil || body.Error.Code != "INTERNAL_ERROR" || body.Error.Message != "Internal server error" || strings.Contains(string(r.body), "role_permissions") {
		t.Fatal("server error must be sanitized without data")
	}
}
