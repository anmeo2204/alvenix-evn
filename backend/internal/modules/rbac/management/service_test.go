package management

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/shared/apperror"
)

var ctx = context.Background()

func str(s string) *string { return &s }

func requireKind(t *testing.T, err error, kind apperror.Kind) *apperror.Error {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != kind {
		t.Fatalf("error = %v, want kind %s", err, kind)
	}
	return appErr
}

func requireFields(t *testing.T, err error, want ...apperror.FieldError) {
	t.Helper()
	appErr := requireKind(t, err, apperror.Validation)
	if !slices.Equal(appErr.Fields, want) {
		t.Fatalf("fields = %v, want %v", appErr.Fields, want)
	}
}

func field(name, code string) apperror.FieldError {
	return apperror.FieldError{Field: name, Code: code}
}

func names(roles []Role) []string {
	out := []string{}
	for _, r := range roles {
		out = append(out, r.Name)
	}
	return out
}

func TestListPermissionsIsTheSortedCatalog(t *testing.T) {
	items := NewService(newFakeDB()).ListPermissions()
	var got []string
	for _, item := range items {
		if item.Description == "" {
			t.Errorf("%s has no description", item.Name)
		}
		got = append(got, item.Name)
	}
	want := []string{
		"calendar.create", "calendar.delete", "calendar.list", "calendar.publish", "calendar.read", "calendar.update",
		"categories.create", "categories.delete", "categories.list", "categories.read", "categories.reorder", "categories.update",
		"content.create", "content.delete", "content.list", "content.publish", "content.purge", "content.read", "content.restore", "content.update",
		"media.create", "media.delete", "media.list", "media.publish", "media.purge", "media.read", "media.restore", "media.update",
		"media_folders.create", "media_folders.delete", "media_folders.list", "media_folders.update",
		"roles.manage", "roles.read", "roster.approve", "roster.list", "roster.read", "roster.swap", "roster.update", "rosterreport.export", "rosterreport.read", "staff.create", "staff.list", "staff.read", "staff.update", "tags.create", "tags.delete", "tags.list", "tags.read", "tags.update",
		"users.credentials.manage", "users.manage", "users.read", "users.roles.manage", "users.roles.read",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("permissions = %v, want %v", got, want)
	}
	if len(rbac.Catalog()) != len(items) {
		t.Fatalf("%d items for a catalog of %d", len(items), len(rbac.Catalog()))
	}
}

func TestListRolesSortedByNameThenID(t *testing.T) {
	db := newFakeDB()
	db.addRole("Zeta")
	db.addRole("alpha", "content.read")
	db.addRole("alpha ")
	roles, err := NewService(db).ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Byte order: "Zeta" < "admin" < "alpha" < "alpha " < "editor" < "viewer".
	want := []string{"Zeta", "admin", "alpha", "alpha ", "editor", "viewer"}
	if got := names(roles); !slices.Equal(got, want) {
		t.Fatalf("order = %q, want %q", got, want)
	}
}

func TestListRolesEmptyIsNotNil(t *testing.T) {
	db := newFakeDB()
	db.roles = map[string]Role{}
	roles, err := NewService(db).ListRoles(ctx)
	if err != nil || roles == nil || len(roles) != 0 {
		t.Fatalf("roles = %#v, err = %v", roles, err)
	}
}

func TestCreateRole(t *testing.T) {
	db := newFakeDB()
	svc := NewService(db)
	role, err := svc.CreateRole(ctx, RoleInput{Name: str("  Support  ")})
	if err != nil {
		t.Fatal(err)
	}
	if role.Name != "Support" || role.IsSystem || role.Description != "" || role.Permissions == nil || len(role.Permissions) != 0 {
		t.Fatalf("role = %#v", role)
	}
	described, err := svc.CreateRole(ctx, RoleInput{Name: str("Billing"), Description: str("Handles billing")})
	if err != nil || described.Description != "Handles billing" {
		t.Fatalf("role = %#v, err = %v", described, err)
	}
}

func TestCreateRoleNameRules(t *testing.T) {
	long := strings.Repeat("é", 101) // 101 runes, 202 bytes
	for _, tc := range []struct {
		name string
		in   RoleInput
		want apperror.FieldError
	}{
		{"missing", RoleInput{}, field("name", "required")},
		{"empty", RoleInput{Name: str("")}, field("name", "min")},
		{"only spaces", RoleInput{Name: str("   \t")}, field("name", "min")},
		{"101 runes", RoleInput{Name: str(long)}, field("name", "max")},
		{"101 runes after trim", RoleInput{Name: str("  " + long + "  ")}, field("name", "max")},
		{"NUL", RoleInput{Name: str("a\x00b")}, field("name", "format")},
		{"description NUL", RoleInput{Name: str("ok"), Description: str("a\x00b")}, field("description", "format")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFakeDB()
			_, err := NewService(db).CreateRole(ctx, tc.in)
			requireFields(t, err, tc.want)
			if db.writes != 0 || len(db.calls) != 0 {
				t.Fatalf("validation failure reached the repository: %v", db.calls)
			}
		})
	}
	// 100 runes after trim is accepted (200 bytes).
	if _, err := NewService(newFakeDB()).CreateRole(ctx, RoleInput{Name: str(" " + strings.Repeat("é", 100) + " ")}); err != nil {
		t.Fatalf("100 runes rejected: %v", err)
	}
}

func TestCreateRoleDuplicateAndReservedNamesConflict(t *testing.T) {
	db := newFakeDB()
	db.addRole("Support")
	svc := NewService(db)
	for _, name := range []string{"Support", "support", "  SUPPORT ", "admin", "Admin", "EDITOR", " viewer ", "developer", "Developer"} {
		_, err := svc.CreateRole(ctx, RoleInput{Name: str(name)})
		requireKind(t, err, apperror.Conflict)
	}
	if len(db.roles) != 4 {
		t.Fatalf("roles = %d, want 4 (3 system + Support)", len(db.roles))
	}
}

func TestUpdateRole(t *testing.T) {
	db := newFakeDB()
	id := db.addRole("Support")
	before := db.roles[id]
	svc := NewService(db)

	got, err := svc.UpdateRole(ctx, strings.ToUpper(id), RoleInput{Description: str("only description")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Support" || got.Description != "only description" || !got.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("role = %#v", got)
	}
	got, err = svc.UpdateRole(ctx, id, RoleInput{Name: str("  Helpdesk ")})
	if err != nil || got.Name != "Helpdesk" || got.Description != "only description" {
		t.Fatalf("role = %#v, err = %v", got, err)
	}
	// Renaming to its own name in another case is not a conflict.
	if got, err = svc.UpdateRole(ctx, id, RoleInput{Name: str("HELPDESK")}); err != nil || got.Name != "HELPDESK" {
		t.Fatalf("role = %#v, err = %v", got, err)
	}
}

func TestUpdateRoleErrors(t *testing.T) {
	db := newFakeDB()
	id := db.addRole("Support")
	db.addRole("Billing")
	svc := NewService(db)
	for _, tc := range []struct {
		name string
		id   string
		in   RoleInput
		kind apperror.Kind
	}{
		{"nothing sent", id, RoleInput{}, apperror.Validation},
		{"empty name", id, RoleInput{Name: str(" ")}, apperror.Validation},
		{"bad id", "nope", RoleInput{Name: str("x")}, apperror.Validation},
		{"unknown role", uid(999), RoleInput{Name: str("x")}, apperror.NotFound},
		{"duplicate name", id, RoleInput{Name: str("billing")}, apperror.Conflict},
		{"reserved name", id, RoleInput{Name: str("Admin")}, apperror.Conflict},
		{"developer reserved", id, RoleInput{Name: str("Developer")}, apperror.Conflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := db.snapshot()
			_, err := svc.UpdateRole(ctx, tc.id, tc.in)
			requireKind(t, err, tc.kind)
			if !slices.Equal(names(mustList(t, db)), names(mustList(t, before))) || db.roles[id].UpdatedAt != before.roles[id].UpdatedAt {
				t.Fatal("failed update changed data")
			}
		})
	}
	_, err := svc.UpdateRole(ctx, "nope", RoleInput{})
	requireFields(t, err, field("id", "uuid"))
}

func mustList(t *testing.T, db *fakeDB) []Role {
	t.Helper()
	roles, _ := db.ListRoles(ctx)
	return roles
}

func TestSystemRolesAreImmutable(t *testing.T) {
	for _, id := range []string{adminRole, editorRole, viewerRole} {
		db := newFakeDB()
		before := db.snapshot()
		svc := NewService(db)
		_, err := svc.UpdateRole(ctx, id, RoleInput{Description: str("changed")})
		requireKind(t, err, apperror.Forbidden)
		_, err = svc.UpdateRole(ctx, id, RoleInput{Name: str("renamed")})
		requireKind(t, err, apperror.Forbidden)
		requireKind(t, svc.DeleteRole(ctx, id), apperror.Forbidden)
		_, err = svc.ReplaceRolePermissions(ctx, uid(1001), id, []string{"content.read"})
		requireKind(t, err, apperror.Forbidden)
		_, err = svc.ReplaceRolePermissions(ctx, uid(1001), id, []string{})
		requireKind(t, err, apperror.Forbidden)
		if db.writes != 0 {
			t.Fatalf("system role %s: %d write calls", id, db.writes)
		}
		if !slices.EqualFunc(mustList(t, db), mustList(t, before), func(a, b Role) bool {
			return a.Name == b.Name && a.Description == b.Description && slices.Equal(a.Permissions, b.Permissions) && a.UpdatedAt.Equal(b.UpdatedAt)
		}) {
			t.Fatalf("system role %s changed", id)
		}
	}
}

func TestDeleteRole(t *testing.T) {
	db := newFakeDB()
	free := db.addRole("Free", "content.read")
	used := db.addRole("Used")
	db.addUser(1, true, used)
	svc := NewService(db)

	requireKind(t, svc.DeleteRole(ctx, used), apperror.Conflict)
	if _, ok := db.roles[used]; !ok || db.writes != 0 {
		t.Fatal("assigned role was deleted")
	}
	requireKind(t, svc.DeleteRole(ctx, uid(999)), apperror.NotFound)
	requireFields(t, svc.DeleteRole(ctx, "nope"), field("id", "uuid"))
	if err := svc.DeleteRole(ctx, strings.ToUpper(free)); err != nil {
		t.Fatal(err)
	}
	if _, ok := db.roles[free]; ok {
		t.Fatal("unassigned role still exists")
	}
}

func TestReplaceRolePermissions(t *testing.T) {
	db := newFakeDB()
	id := db.addRole("Support", "content.read")
	svc := NewService(db)

	role, err := svc.ReplaceRolePermissions(ctx, uid(1001), strings.ToUpper(id), []string{"roles.read", "content.update", "content.create"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"content.create", "content.update", "roles.read"}; !slices.Equal(role.Permissions, want) {
		t.Fatalf("permissions = %v, want %v", role.Permissions, want)
	}
	role, err = svc.ReplaceRolePermissions(ctx, uid(1001), id, []string{})
	if err != nil || role.Permissions == nil || len(role.Permissions) != 0 {
		t.Fatalf("empty list: %#v, %v", role, err)
	}
	// A nil list (not reachable from the handler) is also an empty replacement.
	if _, err = svc.ReplaceRolePermissions(ctx, uid(1001), id, nil); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceRolePermissionsStatelessValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		perms []string
		want  []apperror.FieldError
	}{
		{"duplicate", []string{"content.read", "content.read"}, []apperror.FieldError{field("permissions", "unique")}},
		{"outside catalog", []string{"content.archive"}, []apperror.FieldError{field("permissions", "oneof")}},
		{"empty name", []string{""}, []apperror.FieldError{field("permissions", "oneof")}},
		{"case differs", []string{"Content.Read"}, []apperror.FieldError{field("permissions", "oneof")}},
		{"duplicate and unknown", []string{"x", "x"}, []apperror.FieldError{field("permissions", "oneof"), field("permissions", "unique")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFakeDB()
			id := db.addRole("Support", "content.read")
			_, err := NewService(db).ReplaceRolePermissions(ctx, uid(1001), id, tc.perms)
			requireFields(t, err, tc.want...)
			if db.writes != 0 || len(db.calls) != 0 {
				t.Fatalf("validation failure reached the repository: %v", db.calls)
			}
		})
	}
}

func TestReplaceRolePermissionsStatefulRules(t *testing.T) {
	db := newFakeDB()
	id := db.addRole("Support", "content.read")
	actor := db.addUser(1, true, id)
	svc := NewService(db)

	// Stateless 400 wins over a stateful 404 / 403.
	_, err := svc.ReplaceRolePermissions(ctx, actor, uid(999), []string{"nope"})
	requireKind(t, err, apperror.Validation)
	_, err = svc.ReplaceRolePermissions(ctx, actor, "bad", []string{"content.read"})
	requireFields(t, err, field("id", "uuid"))
	_, err = svc.ReplaceRolePermissions(ctx, actor, uid(999), []string{"content.read"})
	requireKind(t, err, apperror.NotFound)
	// The actor holds this role.
	_, err = svc.ReplaceRolePermissions(ctx, actor, id, []string{"content.create"})
	requireKind(t, err, apperror.Forbidden)
	if db.writes != 0 || !slices.Equal(db.roles[id].Permissions, []string{"content.read"}) {
		t.Fatalf("role changed: %v (writes %d)", db.roles[id].Permissions, db.writes)
	}
	// Another user may change it.
	other := db.addUser(2, true)
	if _, err = svc.ReplaceRolePermissions(ctx, other, id, []string{"content.create"}); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceRolePermissionsIsAtomic(t *testing.T) {
	db := newFakeDB()
	id := db.addRole("Support", "content.read", "content.update")
	db.catalogMissing = true
	_, err := NewService(db).ReplaceRolePermissions(ctx, uid(1001), id, []string{"roles.read"})
	appErr := requireKind(t, err, apperror.Internal)
	if !errors.Is(appErr, ErrPermissionMissing) {
		t.Fatalf("cause lost: %v", appErr.Cause)
	}
	if got := db.roles[id].Permissions; !slices.Equal(got, []string{"content.read", "content.update"}) {
		t.Fatalf("permissions after failed replace = %v", got)
	}
}

func TestUserRoles(t *testing.T) {
	db := newFakeDB()
	custom := db.addRole("Support")
	user := db.addUser(1, true, viewerRole, custom, adminRole)
	empty := db.addUser(2, true)
	svc := NewService(db)

	roles, err := svc.UserRoles(ctx, strings.ToUpper(user))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(roles), []string{"Support", "admin", "viewer"}; !slices.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	roles, err = svc.UserRoles(ctx, empty)
	if err != nil || roles == nil || len(roles) != 0 {
		t.Fatalf("empty user: %#v, %v", roles, err)
	}
	_, err = svc.UserRoles(ctx, uid(999))
	requireKind(t, err, apperror.NotFound)
	_, err = svc.UserRoles(ctx, "nope")
	requireFields(t, err, field("id", "uuid"))
}

func TestReplaceUserRoles(t *testing.T) {
	db := newFakeDB()
	custom := db.addRole("Support")
	actor := db.addUser(1, true, adminRole)
	target := db.addUser(2, true, viewerRole)
	db.addUser(3, true, adminRole) // keeps an active admin
	svc := NewService(db)

	roles, err := svc.ReplaceUserRoles(ctx, actor, strings.ToUpper(target), []string{strings.ToUpper(custom), editorRole})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(roles), []string{"Support", "editor"}; !slices.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	roles, err = svc.ReplaceUserRoles(ctx, actor, target, []string{})
	if err != nil || roles == nil || len(roles) != 0 {
		t.Fatalf("empty replace: %#v, %v", roles, err)
	}
}

func TestReplaceUserRolesStatelessValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		roles []string
		want  []apperror.FieldError
	}{
		{"bad format", []string{"nope"}, []apperror.FieldError{field("roles", "uuid")}},
		{"empty id", []string{""}, []apperror.FieldError{field("roles", "uuid")}},
		{"duplicate", []string{viewerRole, viewerRole}, []apperror.FieldError{field("roles", "unique")}},
		{"duplicate ignoring case", []string{viewerRole, strings.ToUpper(viewerRole)}, []apperror.FieldError{field("roles", "unique")}},
		{"bad and duplicate", []string{"x", viewerRole, viewerRole}, []apperror.FieldError{field("roles", "uuid"), field("roles", "unique")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFakeDB()
			actor := db.addUser(1, true, adminRole)
			target := db.addUser(2, true, editorRole)
			_, err := NewService(db).ReplaceUserRoles(ctx, actor, target, tc.roles)
			requireFields(t, err, tc.want...)
			if len(db.calls) != 0 || len(db.userRoles[target]) != 1 {
				t.Fatalf("validation failure reached the repository: %v", db.calls)
			}
		})
	}
}

func TestReplaceUserRolesNotFound(t *testing.T) {
	db := newFakeDB()
	actor := db.addUser(1, true, adminRole)
	target := db.addUser(2, true, editorRole)
	svc := NewService(db)

	_, err := svc.ReplaceUserRoles(ctx, actor, uid(999), []string{viewerRole})
	requireKind(t, err, apperror.NotFound)
	_, err = svc.ReplaceUserRoles(ctx, actor, "nope", []string{viewerRole})
	requireFields(t, err, field("id", "uuid"))
	// Unknown role: 400 exists, nothing changes.
	_, err = svc.ReplaceUserRoles(ctx, actor, target, []string{viewerRole, uid(999)})
	requireFields(t, err, field("roles", "exists"))
	if got := db.userRoles[target]; len(got) != 1 || !got[editorRole] || db.writes != 0 {
		t.Fatalf("roles changed: %v", got)
	}
}

func TestReplaceUserRolesSelfIsForbiddenBeforeAnyDatabaseAccess(t *testing.T) {
	db := newFakeDB()
	actor := db.addUser(1, true, adminRole)
	db.addUser(2, true, adminRole)
	svc := NewService(db)
	for _, roles := range [][]string{{adminRole}, {}, {viewerRole}} { // no-op, empty, change
		_, err := svc.ReplaceUserRoles(ctx, uid(1001), actor, roles)
		requireKind(t, err, apperror.Forbidden)
		_, err = svc.ReplaceUserRoles(ctx, strings.ToUpper(actor), actor, roles)
		requireKind(t, err, apperror.Forbidden)
	}
	if len(db.calls) != 0 || !db.userRoles[actor][adminRole] {
		t.Fatalf("self change touched the repository: %v", db.calls)
	}
	// Invalid input still reports 400 first.
	_, err := svc.ReplaceUserRoles(ctx, actor, actor, []string{"nope"})
	requireKind(t, err, apperror.Validation)
}

func TestReplaceUserRolesCheckOrderAndLockOrder(t *testing.T) {
	db := newFakeDB()
	actor := db.addUser(1, true, db.addRole("Manager", "users.roles.manage"))
	target := db.addUser(2, true)
	if _, err := NewService(db).ReplaceUserRoles(ctx, actor, target, []string{viewerRole}); err != nil {
		t.Fatal(err)
	}
	want := []string{"LockUser", "LockRoles", "ListRoles", "UserRoles", "IsDeveloper", "ReplaceUserRoles", "UserRoles"}
	if !slices.Equal(db.calls, want) {
		t.Fatalf("calls = %v, want %v", db.calls, want)
	}
}

func TestAdminMappingNeverChanges(t *testing.T) {
	db := newFakeDB()
	want := slices.Clone(db.roles[adminRole].Permissions)
	manager := db.addRole("Manager", "roles.manage", "users.roles.manage")
	actor := db.addUser(1, true, manager)
	target := db.addUser(2, true, adminRole)
	db.addUser(3, true, adminRole)
	svc := NewService(db)
	_, _ = svc.UpdateRole(ctx, adminRole, RoleInput{Description: str("x")})
	_ = svc.DeleteRole(ctx, adminRole)
	_, _ = svc.ReplaceRolePermissions(ctx, actor, adminRole, []string{})
	_, _ = svc.ReplaceUserRoles(ctx, actor, target, []string{})
	if !slices.Equal(db.roles[adminRole].Permissions, want) {
		t.Fatalf("admin permissions = %v, want %v", db.roles[adminRole].Permissions, want)
	}
}

func TestRepositoryErrorsAreInternalAndKeepTheCause(t *testing.T) {
	svc := NewService(failingRepo{err: errDriver})
	check := func(name string, err error) {
		t.Helper()
		appErr := requireKind(t, err, apperror.Internal)
		if !errors.Is(appErr, errDriver) || appErr.PublicMessage != "" {
			t.Fatalf("%s: cause/message wrong: %#v", name, appErr)
		}
	}
	_, err := svc.ListRoles(ctx)
	check("list", err)
	_, err = svc.CreateRole(ctx, RoleInput{Name: str("x")})
	check("create", err)
	_, err = svc.UpdateRole(ctx, uid(5), RoleInput{Name: str("x")})
	check("update", err)
	check("delete", svc.DeleteRole(ctx, uid(5)))
	_, err = svc.ReplaceRolePermissions(ctx, uid(1), uid(5), nil)
	check("replace permissions", err)
	_, err = svc.UserRoles(ctx, uid(5))
	check("user roles", err)
	_, err = svc.ReplaceUserRoles(ctx, uid(1), uid(5), nil)
	check("replace user roles", err)
}

func TestDeveloperProtectionAndNewProtectedPermissions(t *testing.T) {
	for _, actorDeveloper := range []bool{false, true} {
		t.Run(fmt.Sprint(actorDeveloper), func(t *testing.T) {
			db := newFakeDB()
			dev := db.addRole("DeVeLoPeR")
			actor := db.addUser(1, true, adminRole)
			if actorDeveloper {
				db.userRoles[actor][dev] = true
			}
			target := db.addUser(2, true, dev)
			db.addUser(3, true, adminRole)
			svc := NewService(db)
			for _, ids := range [][]string{{dev}, {}, {viewerRole}} {
				_, err := svc.ReplaceUserRoles(ctx, actor, target, ids)
				requireKind(t, err, apperror.Forbidden)
			}
			ordinary := db.addUser(4, true)
			_, err := svc.ReplaceUserRoles(ctx, actor, ordinary, []string{dev})
			requireKind(t, err, apperror.Forbidden)
			_, err = svc.UpdateRole(ctx, dev, RoleInput{Description: str("changed")})
			requireKind(t, err, apperror.Forbidden)
			requireKind(t, svc.DeleteRole(ctx, dev), apperror.Forbidden)
			_, err = svc.ReplaceRolePermissions(ctx, actor, dev, []string{})
			requireKind(t, err, apperror.Forbidden)
			role := db.addRole("support")
			if _, err = svc.ReplaceRolePermissions(ctx, actor, role, []string{"users.read"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Scope rules: a non-developer grants or removes only what they hold and never
// the protected administration permissions; developer grants anything.
func TestActorScope(t *testing.T) {
	setup := func() (*fakeDB, *Service, string, string) {
		db := newFakeDB()
		db.scoped = true
		manager := db.addRole("Manager", "roles.manage", "users.roles.manage", "content.read", "content.update")
		actor := db.addUser(1, true, manager)
		return db, NewService(db), actor, manager
	}
	t.Run("grant only held, never protected", func(t *testing.T) {
		db, svc, actor, _ := setup()
		role := db.addRole("Support", "content.read")
		if _, err := svc.ReplaceRolePermissions(ctx, actor, role, []string{"content.read", "content.update"}); err != nil {
			t.Fatal(err)
		}
		for _, perms := range [][]string{{"content.delete"}, {"content.read", "roles.manage"}, {"users.manage"}} {
			_, err := svc.ReplaceRolePermissions(ctx, actor, role, perms)
			requireKind(t, err, apperror.Forbidden)
		}
	})
	t.Run("cannot remove what is not held", func(t *testing.T) {
		db, svc, actor, _ := setup()
		role := db.addRole("Support", "content.read", "content.delete")
		_, err := svc.ReplaceRolePermissions(ctx, actor, role, []string{"content.read"})
		requireKind(t, err, apperror.Forbidden)
	})
	t.Run("orphan permissions can be removed", func(t *testing.T) {
		db, svc, actor, _ := setup()
		role := db.addRole("Support", "content.read", "legacy.read")
		if _, err := svc.ReplaceRolePermissions(ctx, actor, role, []string{"content.read"}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("cannot rename or delete a peer admin role", func(t *testing.T) {
		db, svc, _, _ := setup()
		peer := db.addRole("Peer", "roles.manage")
		_, err := svc.UpdateRole(principalCtx(uid(1001)), peer, RoleInput{Description: str("x")})
		requireKind(t, err, apperror.Forbidden)
		requireKind(t, svc.DeleteRole(principalCtx(uid(1001)), peer), apperror.Forbidden)
	})
	t.Run("assign only roles within scope", func(t *testing.T) {
		db, svc, actor, manager := setup()
		target := db.addUser(2, true)
		reader := db.addRole("Reader", "content.read")
		if _, err := svc.ReplaceUserRoles(ctx, actor, target, []string{reader}); err != nil {
			t.Fatal(err)
		}
		for _, ids := range [][]string{{reader, manager}, {viewerRole}} {
			_, err := svc.ReplaceUserRoles(ctx, actor, target, ids)
			requireKind(t, err, apperror.Forbidden)
		}
	})
	t.Run("developer grants protected permissions", func(t *testing.T) {
		db := newFakeDB()
		db.scoped = true
		dev := db.addRole("developer")
		actor := db.addUser(1, true, dev)
		role := db.addRole("Admins")
		if _, err := NewService(db).ReplaceRolePermissions(ctx, actor, role, []string{"roles.manage", "users.manage"}); err != nil {
			t.Fatal(err)
		}
	})
}

func principalCtx(userID string) context.Context {
	return identity.WithPrincipal(context.Background(), identity.Principal{User: identity.User{ID: userID}})
}
