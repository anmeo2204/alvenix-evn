package postgres

import (
	"context"
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/rbac"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests skip without IDENTITY_TEST_DATABASE_URL (see newSchemaPool) and
// run in a disposable random schema of the dedicated golang_core_test database.

func newAuthz(pool *pgxpool.Pool) *rbac.AuthorizationService {
	return rbac.NewAuthorizationService(New(pool))
}

func requireHas(t *testing.T, ctx context.Context, svc *rbac.AuthorizationService, user string, p rbac.Permission, want bool) {
	t.Helper()
	got, err := svc.HasPermission(ctx, user, p)
	if err != nil {
		t.Fatalf("HasPermission(%s) error: %v", p, err)
	}
	if got != want {
		t.Fatalf("HasPermission(%s) = %v, want %v", p, got, want)
	}
}

func mapRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, roleID, permission string) {
	t.Helper()
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1::uuid, id FROM permissions WHERE name = $2`, roleID, permission)
}

func grantRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, roleID string) {
	t.Helper()
	exec(t, ctx, pool, `INSERT INTO user_roles (user_id, role_id) VALUES ($1::uuid, $2::uuid)`, userID, roleID)
}

func seedCatalog(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, def := range rbac.Catalog() {
		insertPermission(t, ctx, pool, string(def.Name))
	}
}

func TestIntegrationHasPermissionUnionOverRoles(t *testing.T) {
	ctx, pool := newDB(t)
	seedCatalog(t, ctx, pool)
	svc := newAuthz(pool)

	none := insertUser(t, ctx, pool, "none@example.com", true)
	one := insertUser(t, ctx, pool, "one@example.com", true)
	many := insertUser(t, ctx, pool, "many@example.com", true)
	emptyRole := insertUser(t, ctx, pool, "empty@example.com", true)

	a := insertRole(t, ctx, pool, "role-a", false)
	b := insertRole(t, ctx, pool, "role-b", false)
	c := insertRole(t, ctx, pool, "role-c", false)
	unmapped := insertRole(t, ctx, pool, "role-unmapped", false)
	mapRole(t, ctx, pool, a, "content.read")
	mapRole(t, ctx, pool, a, "content.create")
	mapRole(t, ctx, pool, b, "content.create") // overlaps with a
	mapRole(t, ctx, pool, b, "roles.read")
	mapRole(t, ctx, pool, c, "users.roles.read")
	grantRole(t, ctx, pool, one, a)
	grantRole(t, ctx, pool, many, a)
	grantRole(t, ctx, pool, many, b)
	grantRole(t, ctx, pool, many, c)
	grantRole(t, ctx, pool, emptyRole, unmapped)

	want := map[string]map[rbac.Permission]bool{
		none:      {},
		emptyRole: {},
		one:       {rbac.ContentRead: true, rbac.ContentCreate: true},
		many:      {rbac.ContentRead: true, rbac.ContentCreate: true, rbac.RolesRead: true, rbac.UsersRolesRead: true},
	}
	for user, perms := range want {
		for _, def := range rbac.Catalog() {
			requireHas(t, ctx, svc, user, def.Name, perms[def.Name])
		}
	}
}

func TestIntegrationHasPermissionNoRoleNameBypass(t *testing.T) {
	ctx, pool := newDB(t)
	seedCatalog(t, ctx, pool)
	svc := newAuthz(pool)

	custom := insertUser(t, ctx, pool, "custom@example.com", true)
	system := insertUser(t, ctx, pool, "system@example.com", true)
	customAdmin := insertRole(t, ctx, pool, "AdMiN", false)
	grantRole(t, ctx, pool, custom, customAdmin)
	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, custom, def.Name, false)
	}
	// A system-flagged role named admin with no mapping is denied as well.
	exec(t, ctx, pool, `UPDATE roles SET name = 'admin', is_system = true WHERE id = $1::uuid`, customAdmin)
	grantRole(t, ctx, pool, system, customAdmin)
	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, custom, def.Name, false)
		requireHas(t, ctx, svc, system, def.Name, false)
	}
}

func TestIntegrationDeveloperRoleGrantsCatalogWithoutMappings(t *testing.T) {
	ctx, pool := newDB(t)
	seedCatalog(t, ctx, pool)
	svc := newAuthz(pool)

	user := insertUser(t, ctx, pool, "developer@example.com", true)
	other := insertUser(t, ctx, pool, "plain@example.com", true)
	role := insertRole(t, ctx, pool, "Developer", false)
	plain := insertRole(t, ctx, pool, "Administrator", false)
	grantRole(t, ctx, pool, user, role)
	grantRole(t, ctx, pool, other, plain)

	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, user, def.Name, true)
		requireHas(t, ctx, svc, other, def.Name, false)
	}
	exec(t, ctx, pool, `DELETE FROM user_roles WHERE user_id = $1::uuid`, user)
	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, user, def.Name, false)
	}
}

func TestIntegrationHasPermissionWithBootstrappedMatrixAndNoDefault(t *testing.T) {
	ctx, pool := newDB(t)
	repo := New(pool)
	svc := rbac.NewAuthorizationService(repo)
	admin := insertUser(t, ctx, pool, "admin@example.com", true)
	other := insertUser(t, ctx, pool, "other@example.com", true)
	if err := rbactest.SyncAndGrantAdmin(ctx, pool, "admin@example.com"); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, admin, def.Name, true)
		requireHas(t, ctx, svc, other, def.Name, false)
	}
	// Removing the mappings of the system admin role removes the access: the
	// role name carries no authority of its own.
	exec(t, ctx, pool, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE name = 'admin')`)
	for _, def := range rbac.Catalog() {
		requireHas(t, ctx, svc, admin, def.Name, false)
	}
}

func TestIntegrationHasPermissionNonCatalogNeverGrantedEvenIfStored(t *testing.T) {
	ctx, pool := newDB(t)
	svc := newAuthz(pool)
	user := insertUser(t, ctx, pool, "user@example.com", true)
	role := insertRole(t, ctx, pool, "custom", false)
	insertPermission(t, ctx, pool, "custom.thing")
	mapRole(t, ctx, pool, role, "custom.thing")
	grantRole(t, ctx, pool, user, role)
	requireHas(t, ctx, svc, user, "custom.thing", false)
	requireHas(t, ctx, svc, user, "", false)
	requireHas(t, ctx, svc, "", rbac.ContentRead, false)
	// The repository itself still answers from the tables for a stored name.
	if ok, err := New(pool).UserHasPermission(ctx, user, "custom.thing"); err != nil || !ok {
		t.Fatalf("repository result = %v, %v", ok, err)
	}
}

func TestIntegrationPermissionChangesApplyToNextCall(t *testing.T) {
	ctx, pool := newDB(t)
	seedCatalog(t, ctx, pool)
	svc := newAuthz(pool) // same pool and service for every step: no cache
	user := insertUser(t, ctx, pool, "user@example.com", true)
	role := insertRole(t, ctx, pool, "custom", false)

	requireHas(t, ctx, svc, user, rbac.ContentUpdate, false)
	grantRole(t, ctx, pool, user, role)
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, false)
	mapRole(t, ctx, pool, role, "content.update")
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, true)
	exec(t, ctx, pool, `DELETE FROM role_permissions WHERE role_id = $1::uuid`, role)
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, false)
	mapRole(t, ctx, pool, role, "content.update")
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, true)
	exec(t, ctx, pool, `DELETE FROM user_roles WHERE user_id = $1::uuid`, user)
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, false)
	grantRole(t, ctx, pool, user, role)
	requireHas(t, ctx, svc, user, rbac.ContentUpdate, true)
}

func TestIntegrationHasPermissionMalformedUserIDReturnsErrorWithoutLeak(t *testing.T) {
	ctx, pool := newDB(t)
	seedCatalog(t, ctx, pool)
	svc := newAuthz(pool)
	const bad = "not-a-uuid-secret-marker"
	allowed, err := svc.HasPermission(ctx, bad, rbac.ContentRead)
	if err == nil || allowed {
		t.Fatalf("malformed id: allowed=%v err=%v, want false and an error", allowed, err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "22P02" {
		t.Fatalf("cause not preserved as SQLSTATE 22P02: %v", err)
	}
	if !strings.HasPrefix(err.Error(), "check permission: ") {
		t.Fatalf("error not wrapped by the service: %q", err.Error())
	}
}

func TestIntegrationHasPermissionDatabaseErrorFailsClosed(t *testing.T) {
	ctx, pool := newDB(t)
	svc := newAuthz(pool)
	user := insertUser(t, ctx, pool, "user@example.com", true)
	pool.Close()
	allowed, err := svc.HasPermission(ctx, user, rbac.ContentRead)
	if err == nil || allowed {
		t.Fatalf("closed pool: allowed=%v err=%v, want false and an error", allowed, err)
	}
}

func TestIntegrationIsDeveloper(t *testing.T) {
	ctx, pool := newDB(t)
	repo := New(pool)
	dev := insertUser(t, ctx, pool, "dev@example.com", true)
	other := insertUser(t, ctx, pool, "other@example.com", true)
	grantRole(t, ctx, pool, dev, insertRole(t, ctx, pool, "DeVeLoPeR", true))
	if ok, err := repo.IsDeveloper(ctx, dev); err != nil || !ok {
		t.Fatalf("developer = %v, %v", ok, err)
	}
	if ok, err := repo.IsDeveloper(ctx, other); err != nil || ok {
		t.Fatalf("other = %v, %v", ok, err)
	}
}
