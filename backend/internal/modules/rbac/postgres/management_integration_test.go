package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/shared/apperror"
)

// These tests skip without IDENTITY_TEST_DATABASE_URL (see newSchemaPool) and
// run in a disposable random schema of the dedicated golang_core_test database.

// newManagement applies the migrations, runs the real bootstrap (catalog and
// the three system roles) and returns the management service over the pool.
func newManagement(t *testing.T) (context.Context, *pgxpool.Pool, *management.Service) {
	t.Helper()
	ctx, pool := newDB(t)
	if err := rbac.NewService(New(pool)).Sync(ctx); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	actor := mgmtAdminUser(t, ctx, pool, "fixture-actor@example.test", true)
	ctx = mgmtPrincipal(t, ctx, pool, actor)
	return ctx, pool, management.NewService(New(pool))
}

func mgmtRoleID(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) string {
	t.Helper()
	return queryString(t, ctx, pool, `SELECT id::text FROM roles WHERE lower(name) = lower($1)`, name)
}

// mgmtManager creates an active user holding a custom role with exactly perms.
func mgmtManager(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string, perms ...string) string {
	t.Helper()
	user := insertUser(t, ctx, pool, email, true)
	role := insertRole(t, ctx, pool, "manager-"+email, false)
	for _, p := range perms {
		mapRole(t, ctx, pool, role, p)
	}
	grantRole(t, ctx, pool, user, role)
	return user
}

func mgmtAdminUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string, active bool) string {
	t.Helper()
	user := insertUser(t, ctx, pool, email, active)
	grantRole(t, ctx, pool, user, mgmtRoleID(t, ctx, pool, "admin"))
	return user
}

func mgmtKind(t *testing.T, err error, kind apperror.Kind) *apperror.Error {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != kind {
		t.Fatalf("error = %v, want kind %s", err, kind)
	}
	return appErr
}

func mgmtStr(s string) *string { return &s }

func mgmtNames(roles []management.Role) []string {
	out := []string{}
	for _, r := range roles {
		out = append(out, r.Name)
	}
	return out
}

func mgmtUserRoleIDs(t *testing.T, ctx context.Context, pool *pgxpool.Pool, user string) []string {
	t.Helper()
	return collect(t, ctx, pool, `SELECT role_id::text FROM user_roles WHERE user_id = $1::uuid`, user)
}

// requireSystemMatrix checks the three system roles still map exactly to the
// code matrix, which management must never change.
func requireSystemMatrix(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	got := rolePermissions(t, ctx, pool)
	for _, role := range rbac.SystemRoles() {
		var want []string
		for _, p := range role.Permissions {
			want = append(want, string(p))
		}
		slices.Sort(want)
		if !slices.Equal(got[role.Name], want) {
			t.Errorf("%s permissions = %v, want %v", role.Name, got[role.Name], want)
		}
	}
}

func TestIntegrationManagementRolesCreateListPatch(t *testing.T) {
	ctx, pool, svc := newManagement(t)

	created, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("  Support  "), Description: mgmtStr("Helps users")})
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "Support" || created.Description != "Helps users" || created.IsSystem || created.Permissions == nil ||
		len(created.Permissions) != 0 || created.CreatedAt.Location() != time.UTC || created.UpdatedAt.Location() != time.UTC {
		t.Fatalf("created = %#v", created)
	}

	// Duplicate names are refused by the unique lower(name) index, in any case
	// and after trim; the system names are refused too.
	for _, name := range []string{"support", " SUPPORT ", "Admin", "EDITOR", "viewer"} {
		_, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr(name)})
		mgmtKind(t, err, apperror.Conflict)
	}
	// The index itself, without the service pre-check (rename path).
	other, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("Billing")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateRole(ctx, other.ID, management.RoleInput{Name: mgmtStr("sUpPoRt")})
	mgmtKind(t, err, apperror.Conflict)
	if got := queryString(t, ctx, pool, `SELECT name FROM roles WHERE id = $1::uuid`, other.ID); got != "Billing" {
		t.Fatalf("name after a rejected rename = %q", got)
	}

	// A NULL description reads as "".
	nullDesc := queryString(t, ctx, pool, `INSERT INTO roles (name, description) VALUES ('Nulled', NULL) RETURNING id::text`)
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1::uuid, id FROM permissions WHERE name IN ('roles.read', 'content.update', 'content.create')`, other.ID)

	roles, err := svc.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Byte order of names (C collation): upper case sorts before lower case.
	want := []string{"Billing", "Nulled", "Support", "admin", "editor", "viewer"}
	if got := mgmtNames(roles); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for _, r := range roles {
		if r.Permissions == nil || !slices.IsSorted(r.Permissions) {
			t.Fatalf("%s permissions = %#v", r.Name, r.Permissions)
		}
		switch r.ID {
		case nullDesc:
			if r.Description != "" || len(r.Permissions) != 0 {
				t.Fatalf("NULL description role = %#v", r)
			}
		case other.ID:
			if !slices.Equal(r.Permissions, []string{"content.create", "content.update", "roles.read"}) {
				t.Fatalf("Billing permissions = %v", r.Permissions)
			}
		}
		if r.CreatedAt.Location() != time.UTC || r.UpdatedAt.Location() != time.UTC {
			t.Fatalf("%s timestamps are not UTC", r.Name)
		}
	}
	adminRole := roles[3]
	if adminRole.Name != "admin" || !adminRole.IsSystem || len(adminRole.Permissions) != 23 {
		t.Fatalf("admin = %#v", adminRole)
	}

	// PATCH bumps updated_at only for a custom role that is changed.
	before := created.UpdatedAt
	patched, err := svc.UpdateRole(ctx, created.ID, management.RoleInput{Description: mgmtStr("")})
	if err != nil {
		t.Fatal(err)
	}
	if patched.Name != "Support" || patched.Description != "" || !patched.UpdatedAt.After(before) || !patched.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("patched = %#v", patched)
	}
	renamed, err := svc.UpdateRole(ctx, created.ID, management.RoleInput{Name: mgmtStr(" Helpdesk ")})
	if err != nil || renamed.Name != "Helpdesk" || renamed.Description != "" {
		t.Fatalf("renamed = %#v, err = %v", renamed, err)
	}
	if _, err := svc.UpdateRole(ctx, strings.ToUpper(created.ID), management.RoleInput{Name: mgmtStr("HELPDESK")}); err != nil {
		t.Fatalf("renaming to its own name in another case: %v", err)
	}
	_, err = svc.UpdateRole(ctx, "00000000-0000-4000-8000-000000000999", management.RoleInput{Name: mgmtStr("x")})
	mgmtKind(t, err, apperror.NotFound)
	requireSystemMatrix(t, ctx, pool)
}

func TestIntegrationManagementSystemRoleImmutable(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtManager(t, ctx, pool, "manager@example.com", "roles.manage", "users.roles.manage")
	before := snapshot(t, ctx, pool)
	for _, name := range []string{"admin", "editor", "viewer"} {
		id := mgmtRoleID(t, ctx, pool, name)
		_, err := svc.UpdateRole(ctx, id, management.RoleInput{Description: mgmtStr("changed")})
		mgmtKind(t, err, apperror.Forbidden)
		_, err = svc.UpdateRole(ctx, id, management.RoleInput{Name: mgmtStr("renamed")})
		mgmtKind(t, err, apperror.Forbidden)
		mgmtKind(t, svc.DeleteRole(ctx, id), apperror.Forbidden)
		_, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, id, []string{"content.read"})
		mgmtKind(t, err, apperror.Forbidden)
		_, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, id, []string{})
		mgmtKind(t, err, apperror.Forbidden)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), before)
	requireSystemMatrix(t, ctx, pool)
}

func TestIntegrationManagementReplacePermissionsAtomic(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtManager(t, ctx, pool, "manager@example.com", "roles.manage")
	role, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("Support")})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, role.ID, []string{"roles.read", "content.update", "content.create"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"content.create", "content.update", "roles.read"}; !slices.Equal(got.Permissions, want) {
		t.Fatalf("permissions = %v, want %v", got.Permissions, want)
	}
	// Replacing keeps the overlap, adds the new and removes the rest.
	got, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, role.ID, []string{"content.update", "content.read"})
	if err != nil || !slices.Equal(got.Permissions, []string{"content.read", "content.update"}) {
		t.Fatalf("second replace = %#v, %v", got, err)
	}
	if n := count(t, ctx, pool, "role_permissions WHERE role_id = '"+role.ID+"'"); n != 2 {
		t.Fatalf("role_permissions rows = %d, want 2", n)
	}

	// A catalog permission without a row means bootstrap has not run for it:
	// the whole replacement fails, nothing is created and nothing changes.
	exec(t, ctx, pool, `DELETE FROM permissions WHERE name = 'content.delete'`)
	permissionRows := count(t, ctx, pool, "permissions")
	before := snapshot(t, ctx, pool)
	_, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, role.ID, []string{"roles.read", "content.delete"})
	appErr := mgmtKind(t, err, apperror.Internal)
	if !errors.Is(appErr, management.ErrPermissionMissing) {
		t.Fatalf("cause = %v", appErr.Cause)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), before)
	if count(t, ctx, pool, "permissions") != permissionRows {
		t.Fatal("management created a permission row")
	}

	// An empty list clears the role.
	got, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, role.ID, []string{})
	if err != nil || got.Permissions == nil || len(got.Permissions) != 0 {
		t.Fatalf("empty replace = %#v, %v", got, err)
	}
	if n := count(t, ctx, pool, "role_permissions WHERE role_id = '"+role.ID+"'"); n != 0 {
		t.Fatalf("role_permissions rows = %d, want 0", n)
	}
	_, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, "00000000-0000-4000-8000-000000000999", []string{})
	mgmtKind(t, err, apperror.NotFound)
}

func TestIntegrationManagementReplacePermissionsActorHeldRole(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtManager(t, ctx, pool, "manager@example.com", "roles.manage", "roles.read")
	held := mgmtRoleID(t, ctx, pool, "manager-manager@example.com")
	before := snapshot(t, ctx, pool)
	_, err := svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, held, []string{"roles.read"})
	mgmtKind(t, err, apperror.Forbidden)
	_, err = svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, actor), actor, held, []string{})
	mgmtKind(t, err, apperror.Forbidden)
	requireSnapshot(t, snapshot(t, ctx, pool), before)
	// Another user may change it.
	other := mgmtManager(t, ctx, pool, "other@example.com", "roles.manage")
	if _, err := svc.ReplaceRolePermissions(mgmtPrincipal(t, ctx, pool, other), other, held, []string{"content.read"}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationManagementDeleteRoleInUse(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	used, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("Used")})
	if err != nil {
		t.Fatal(err)
	}
	free, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("Free")})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1::uuid, id FROM permissions WHERE name = 'content.read'`, free.ID)
	user := insertUser(t, ctx, pool, "user@example.com", true)
	grantRole(t, ctx, pool, user, used.ID)

	before := snapshot(t, ctx, pool)
	mgmtKind(t, svc.DeleteRole(ctx, used.ID), apperror.Conflict)
	requireSnapshot(t, snapshot(t, ctx, pool), before)

	if err := svc.DeleteRole(ctx, strings.ToUpper(free.ID)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, ctx, pool, "roles WHERE id = '"+free.ID+"'"); n != 0 {
		t.Fatal("role still exists")
	}
	if n := count(t, ctx, pool, "role_permissions WHERE role_id = '"+free.ID+"'"); n != 0 {
		t.Fatal("role_permissions did not cascade")
	}
	mgmtKind(t, svc.DeleteRole(ctx, free.ID), apperror.NotFound)
	requireSystemMatrix(t, ctx, pool)
}

func TestIntegrationManagementUserRolesReplaceAndGet(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	target := insertUser(t, ctx, pool, "target@example.com", true)
	custom, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr("Support")})
	if err != nil {
		t.Fatal(err)
	}
	editor, viewer := mgmtRoleID(t, ctx, pool, "editor"), mgmtRoleID(t, ctx, pool, "viewer")

	empty, err := svc.UserRoles(ctx, target)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("user without roles = %#v, %v", empty, err)
	}
	put, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, strings.ToUpper(target), []string{strings.ToUpper(custom.ID), editor})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := mgmtNames(put), []string{"Support", "editor"}; !slices.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	if got := put[1].Permissions; !slices.Equal(got, []string{"categories.manage", "categories.read", "content.create", "content.publish", "content.read", "content.update", "media.read", "media.update", "media.upload", "tags.manage", "tags.read"}) {
		t.Fatalf("editor permissions = %v", got)
	}
	get, err := svc.UserRoles(ctx, target)
	if err != nil || fmt.Sprint(get) != fmt.Sprint(put) {
		t.Fatalf("GET %v != PUT %v (%v)", get, put, err)
	}
	// Replace keeps the overlap, adds and removes.
	put, err = svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{editor, viewer})
	if err != nil || !slices.Equal(mgmtNames(put), []string{"editor", "viewer"}) {
		t.Fatalf("second replace = %v, %v", mgmtNames(put), err)
	}
	put, err = svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{})
	if err != nil || put == nil || len(put) != 0 || len(mgmtUserRoleIDs(t, ctx, pool, target)) != 0 {
		t.Fatalf("empty replace = %#v, %v", put, err)
	}
	_, err = svc.UserRoles(ctx, "00000000-0000-4000-8000-000000000999")
	mgmtKind(t, err, apperror.NotFound)
	_, err = svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, "00000000-0000-4000-8000-000000000999", []string{viewer})
	mgmtKind(t, err, apperror.NotFound)
	requireSystemMatrix(t, ctx, pool)
}

func TestIntegrationManagementUserRolesUnknownRoleChangesNothing(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	target := insertUser(t, ctx, pool, "target@example.com", true)
	viewer := mgmtRoleID(t, ctx, pool, "viewer")
	grantRole(t, ctx, pool, target, viewer)
	before := snapshot(t, ctx, pool)
	_, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{mgmtRoleID(t, ctx, pool, "editor"), "00000000-0000-4000-8000-000000000999"})
	appErr := mgmtKind(t, err, apperror.Validation)
	if !slices.Equal(appErr.Fields, []apperror.FieldError{{Field: "roles", Code: "exists"}}) {
		t.Fatalf("fields = %v", appErr.Fields)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), before)
}

func TestIntegrationManagementUserRolesSelfIsForbidden(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	mgmtAdminUser(t, ctx, pool, "second@example.com", true)
	before := snapshot(t, ctx, pool)
	admin := mgmtRoleID(t, ctx, pool, "admin")
	for _, roles := range [][]string{{admin}, {}, {mgmtRoleID(t, ctx, pool, "viewer")}} {
		_, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, actor, roles)
		mgmtKind(t, err, apperror.Forbidden)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), before)
}

func TestIntegrationManagementUserRolesAssigningAdminNeedsBothPermissions(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	admin := mgmtRoleID(t, ctx, pool, "admin")
	for _, tc := range []struct {
		email string
		perms []string
		ok    bool
	}{
		{"both@example.com", []string{"roles.manage", "users.roles.manage"}, true},
		{"users-only@example.com", []string{"users.roles.manage"}, false},
		{"roles-only@example.com", []string{"roles.manage"}, false},
	} {
		t.Run(tc.email, func(t *testing.T) {
			actor := mgmtManager(t, ctx, pool, tc.email, tc.perms...)
			target := insertUser(t, ctx, pool, "target-"+tc.email, true)
			_, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{admin})
			if tc.ok {
				if err != nil || !slices.Equal(mgmtUserRoleIDs(t, ctx, pool, target), []string{admin}) {
					t.Fatalf("err = %v, roles = %v", err, mgmtUserRoleIDs(t, ctx, pool, target))
				}
				return
			}
			mgmtKind(t, err, apperror.Forbidden)
			if got := mgmtUserRoleIDs(t, ctx, pool, target); len(got) != 0 {
				t.Fatalf("roles = %v", got)
			}
		})
	}
	// Without the admin role in the requested set only users.roles.manage is needed.
	actor := mgmtManager(t, ctx, pool, "plain@example.com", "users.roles.manage")
	target := insertUser(t, ctx, pool, "plain-target@example.com", true)
	if _, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{mgmtRoleID(t, ctx, pool, "viewer")}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationManagementLastAdminSequential(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	exec(t, ctx, pool, `DELETE FROM user_roles WHERE user_id=(SELECT id FROM users WHERE email='fixture-actor@example.test')`)
	actor := mgmtManager(t, ctx, pool, "manager@example.com", "users.roles.manage")
	only := mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	inactive := mgmtAdminUser(t, ctx, pool, "inactive@example.com", false)
	viewer := mgmtRoleID(t, ctx, pool, "viewer")
	before := snapshot(t, ctx, pool)

	// The inactive admin does not count, so the only active admin is protected.
	for _, roles := range [][]string{{}, {viewer}} {
		_, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, only, roles)
		mgmtKind(t, err, apperror.Conflict)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), before)

	// A second active admin releases the protection; the inactive one never did.
	second := mgmtAdminUser(t, ctx, pool, "second@example.com", true)
	if _, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, only, []string{}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, second, []string{viewer})
	mgmtKind(t, err, apperror.Conflict)
	if got := mgmtUserRoleIDs(t, ctx, pool, second); !slices.Equal(got, []string{mgmtRoleID(t, ctx, pool, "admin")}) {
		t.Fatalf("second admin roles = %v", got)
	}
	// Removing the role from the inactive admin is fine while an active one remains.
	if _, err := svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, inactive, []string{}); err != nil {
		t.Fatal(err)
	}
	requireSystemMatrix(t, ctx, pool)
}

// TestIntegrationManagementLastAdminConcurrent: two active admins each remove
// the other's admin role at the same time. The admin-role row lock serializes
// the transactions, so exactly one succeeds and an active admin remains.
func TestIntegrationManagementLastAdminConcurrent(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	exec(t, ctx, pool, `DELETE FROM user_roles WHERE user_id=(SELECT id FROM users WHERE email='fixture-actor@example.test')`)
	a := mgmtAdminUser(t, ctx, pool, "a@example.com", true)
	b := mgmtAdminUser(t, ctx, pool, "b@example.com", true)
	admin := mgmtRoleID(t, ctx, pool, "admin")
	const rounds = 20
	for round := 0; round < rounds; round++ {
		exec(t, ctx, pool, `DELETE FROM user_roles WHERE role_id = $1::uuid`, admin)
		grantRole(t, ctx, pool, a, admin)
		grantRole(t, ctx, pool, b, admin)

		start := make(chan struct{})
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, pair := range [][2]string{{a, b}, {b, a}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, pair[0]), pair[0], pair[1], []string{})
			}()
		}
		close(start)
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			switch {
			case err == nil:
				succeeded++
			default:
				mgmtKind(t, err, apperror.Forbidden)
			}
		}
		active := count(t, ctx, pool, `user_roles ur JOIN users u ON u.id = ur.user_id WHERE ur.role_id = '`+admin+`' AND u.active`)
		if succeeded != 1 || active != 1 {
			t.Fatalf("round %d: %d request(s) succeeded (errors %v), %d active admin(s) remain; want 1 and 1", round, succeeded, errs, active)
		}
	}
	requireSystemMatrix(t, ctx, pool)
}

// TestIntegrationManagementAssignVersusDeleteConcurrent: assigning a custom
// role and deleting it at the same time. Either the assignment commits and the
// delete conflicts, or the delete commits and the assignment fails with an
// unknown role. Never both, and no dangling assignment.
func TestIntegrationManagementAssignVersusDeleteConcurrent(t *testing.T) {
	ctx, pool, svc := newManagement(t)
	actor := mgmtAdminUser(t, ctx, pool, "admin@example.com", true)
	target := insertUser(t, ctx, pool, "target@example.com", true)
	const rounds = 30
	for round := 0; round < rounds; round++ {
		role, err := svc.CreateRole(ctx, management.RoleInput{Name: mgmtStr(fmt.Sprintf("Racing %d", round))})
		if err != nil {
			t.Fatal(err)
		}
		exec(t, ctx, pool, `DELETE FROM user_roles WHERE user_id = $1::uuid`, target)

		start := make(chan struct{})
		var assignErr, deleteErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, assignErr = svc.ReplaceUserRoles(mgmtPrincipal(t, ctx, pool, actor), actor, target, []string{role.ID})
		}()
		go func() {
			defer wg.Done()
			<-start
			deleteErr = svc.DeleteRole(ctx, role.ID)
		}()
		close(start)
		wg.Wait()

		exists := count(t, ctx, pool, "roles WHERE id = '"+role.ID+"'") == 1
		assigned := len(mgmtUserRoleIDs(t, ctx, pool, target)) == 1
		switch {
		case assignErr == nil && deleteErr != nil:
			mgmtKind(t, deleteErr, apperror.Conflict)
			if !exists || !assigned {
				t.Fatalf("round %d: assigned but exists=%v assigned=%v", round, exists, assigned)
			}
		case assignErr != nil && deleteErr == nil:
			appErr := mgmtKind(t, assignErr, apperror.Validation)
			if !slices.Equal(appErr.Fields, []apperror.FieldError{{Field: "roles", Code: "exists"}}) {
				t.Fatalf("round %d: fields = %v", round, appErr.Fields)
			}
			if exists || assigned {
				t.Fatalf("round %d: deleted but exists=%v assigned=%v", round, exists, assigned)
			}
		default:
			t.Fatalf("round %d: assign error = %v, delete error = %v; want exactly one to fail", round, assignErr, deleteErr)
		}
	}
}

// mgmtPrincipal persists a deterministic real session before the operation.
func mgmtPrincipal(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) context.Context {
	t.Helper()
	h := sha256.Sum256([]byte("management-test:" + id))
	exec(t, ctx, pool, `INSERT INTO sessions(token_hash,user_id,created_at,expires_at,csrf_token) VALUES($1,$2::uuid,clock_timestamp(),clock_timestamp()+interval '1 hour',$3) ON CONFLICT(token_hash) DO NOTHING`, h[:], id, strings.Repeat("s", 43))
	return identity.WithPrincipal(ctx, identity.Principal{User: identity.User{ID: id}, SessionHash: h})
}
