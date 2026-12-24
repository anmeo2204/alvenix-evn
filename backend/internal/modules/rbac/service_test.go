package rbac

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

type fakeUser struct {
	id     string
	active bool
}

// fakeState is what a commit would persist.
type fakeState struct {
	permissions map[string]bool            // name set
	roles       map[string]fakeRole        // lower(name) -> role
	rolePerms   map[string]map[string]bool // role id -> permission names
	userRoles   map[[2]string]bool         // (user id, role id)
}

type fakeRole struct {
	id       string
	name     string
	isSystem bool
}

func newFakeState() fakeState {
	return fakeState{
		permissions: map[string]bool{}, roles: map[string]fakeRole{},
		rolePerms: map[string]map[string]bool{}, userRoles: map[[2]string]bool{},
	}
}

func (s fakeState) clone() fakeState {
	c := newFakeState()
	maps.Copy(c.permissions, s.permissions)
	maps.Copy(c.roles, s.roles)
	maps.Copy(c.userRoles, s.userRoles)
	for id, set := range s.rolePerms {
		c.rolePerms[id] = maps.Clone(set)
	}
	return c
}

// fakeRepo applies a transaction to a copy and keeps it only on success, which
// mirrors commit and rollback.
type fakeRepo struct {
	state        fakeState
	users        map[string]fakeUser
	lookedUp     []string // emails passed to ActiveUserID
	grants       int      // GrantRole calls
	userQueries  int      // ActiveUserID calls
	nextRoleID   int
	commitCalled int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{state: newFakeState(), users: map[string]fakeUser{}}
}

func (r *fakeRepo) InTx(ctx context.Context, fn func(Tx) error) error {
	tx := &fakeTx{repo: r, state: r.state.clone()}
	if err := fn(tx); err != nil {
		return err
	}
	r.state = tx.state
	r.commitCalled++
	return nil
}

type fakeTx struct {
	repo  *fakeRepo
	state fakeState
}

func (t *fakeTx) InsertMissingPermissions(_ context.Context, defs []PermissionDef) error {
	for _, d := range defs {
		t.state.permissions[string(d.Name)] = true
	}
	return nil
}

func (t *fakeTx) PermissionNames(context.Context) ([]string, error) {
	names := make([]string, 0, len(t.state.permissions))
	for n := range t.state.permissions {
		names = append(names, n)
	}
	return names, nil
}

func (t *fakeTx) EnsureSystemRole(_ context.Context, name, _ string) (string, error) {
	key := strings.ToLower(name)
	role, ok := t.state.roles[key]
	if !ok {
		t.repo.nextRoleID++
		role = fakeRole{id: fmt.Sprintf("role-%d", t.repo.nextRoleID), name: name, isSystem: true}
		t.state.roles[key] = role
		t.state.rolePerms[role.id] = map[string]bool{}
	}
	if !role.isSystem {
		return "", fmt.Errorf("%w: %q", ErrReservedRoleName, name)
	}
	return role.id, nil
}

func (t *fakeTx) SetRolePermissions(_ context.Context, roleID string, names []Permission) error {
	set := map[string]bool{}
	for _, n := range names {
		if !t.state.permissions[string(n)] {
			return errors.New("unknown permission")
		}
		set[string(n)] = true
	}
	t.state.rolePerms[roleID] = set
	return nil
}

func (t *fakeTx) ActiveUserID(_ context.Context, email string) (string, error) {
	t.repo.userQueries++
	t.repo.lookedUp = append(t.repo.lookedUp, email)
	u, ok := t.repo.users[email]
	if !ok {
		return "", ErrUserNotFound
	}
	if !u.active {
		return "", ErrUserInactive
	}
	return u.id, nil
}

func (t *fakeTx) GrantRole(_ context.Context, userID, roleID string) error {
	t.repo.grants++
	t.state.userRoles[[2]string{userID, roleID}] = true
	return nil
}

func permissionsOf(t *testing.T, s fakeState, roleName string) []string {
	t.Helper()
	role, ok := s.roles[roleName]
	if !ok {
		t.Fatalf("role %q missing", roleName)
	}
	return slices.Sorted(maps.Keys(s.rolePerms[role.id]))
}

func TestSyncCreatesCatalogAndSystemRolesWithoutTouchingUsers(t *testing.T) {
	repo := newFakeRepo()
	repo.users["you@example.com"] = fakeUser{"u1", true}
	if err := NewService(repo).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.state.permissions) != 23 || len(repo.state.roles) != 3 {
		t.Fatalf("permissions=%d roles=%d", len(repo.state.permissions), len(repo.state.roles))
	}
	for _, role := range SystemRoles() {
		var want []string
		for _, p := range role.Permissions {
			want = append(want, string(p))
		}
		slices.Sort(want)
		if got := permissionsOf(t, repo.state, role.Name); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", role.Name, got, want)
		}
	}
	if repo.userQueries != 0 || repo.grants != 0 || len(repo.state.userRoles) != 0 {
		t.Fatalf("Sync touched users: queries=%d grants=%d user_roles=%d", repo.userQueries, repo.grants, len(repo.state.userRoles))
	}
}

func TestSyncIsIdempotentAndHealsDrift(t *testing.T) {
	repo := newFakeRepo()
	service := NewService(repo)
	if err := service.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := repo.state.clone()
	if err := service.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.state.roles) != 3 || len(repo.state.permissions) != 23 || repo.state.roles["admin"] != before.roles["admin"] {
		t.Fatal("second Sync changed the catalog or created duplicates")
	}
	admin, editor := repo.state.roles["admin"].id, repo.state.roles["editor"].id
	delete(repo.state.rolePerms[admin], "content.delete")
	repo.state.rolePerms[editor]["roles.manage"] = true
	if err := service.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.state.rolePerms[admin]) != 23 || len(repo.state.rolePerms[editor]) != 11 || repo.state.rolePerms[editor]["roles.manage"] {
		t.Fatalf("drift not healed: admin=%v editor=%v", repo.state.rolePerms[admin], repo.state.rolePerms[editor])
	}
}

func TestSyncAndGrantAdminNormalizesEmailAndGrantsOnlyThatUser(t *testing.T) {
	repo := newFakeRepo()
	repo.users["you@example.com"] = fakeUser{"u1", true}
	repo.users["other@example.com"] = fakeUser{"u2", true}
	service := NewService(repo)
	for range 2 {
		if err := service.SyncAndGrantAdmin(t.Context(), "  You@Example.COM "); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"you@example.com", "you@example.com"}; !slices.Equal(repo.lookedUp, want) {
		t.Fatalf("repository saw emails %q, want %q", repo.lookedUp, want)
	}
	adminID := repo.state.roles["admin"].id
	if len(repo.state.userRoles) != 1 || !repo.state.userRoles[[2]string{"u1", adminID}] {
		t.Fatalf("user_roles = %v", repo.state.userRoles)
	}
}

func TestSyncAndGrantAdminFailuresRollBackTheSync(t *testing.T) {
	for name, tc := range map[string]struct {
		email string
		want  error
	}{
		"unknown":    {"nobody@example.com", ErrUserNotFound},
		"inactive":   {"Gone@Example.com", ErrUserInactive},
		"blank":      {"   ", ErrUserNotFound},
		"whitespace": {" \t ", ErrUserNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo()
			repo.users["gone@example.com"] = fakeUser{"u1", false}
			err := NewService(repo).SyncAndGrantAdmin(t.Context(), tc.email)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			s := repo.state
			if repo.commitCalled != 0 || len(s.permissions) != 0 || len(s.roles) != 0 || len(s.rolePerms) != 0 || len(s.userRoles) != 0 || repo.grants != 0 {
				t.Fatalf("state leaked after failure: %+v", s)
			}
		})
	}
}

func TestReservedRoleNameFailsAndLeavesRoleUntouched(t *testing.T) {
	repo := newFakeRepo()
	custom := fakeRole{id: "custom-1", name: "ADMIN", isSystem: false}
	repo.state.roles["admin"] = custom
	repo.state.rolePerms[custom.id] = map[string]bool{"x.custom": true}
	err := NewService(repo).Sync(t.Context())
	if !errors.Is(err, ErrReservedRoleName) || !strings.Contains(err.Error(), "admin") {
		t.Fatalf("error = %v", err)
	}
	if repo.state.roles["admin"] != custom || len(repo.state.rolePerms[custom.id]) != 1 || len(repo.state.permissions) != 0 || len(repo.state.roles) != 1 {
		t.Fatalf("state changed: %+v", repo.state)
	}
}

// TestSyncLeavesCustomRolesAndNonCatalogPermissionsAlone: bootstrap keeps a
// custom role, its mappings, its assignments and a permission outside the
// catalog, with and without -admin-email.
func TestSyncLeavesCustomRolesAndNonCatalogPermissionsAlone(t *testing.T) {
	for name, run := range map[string]func(*Service) error{
		"Sync":              func(s *Service) error { return s.Sync(t.Context()) },
		"SyncAndGrantAdmin": func(s *Service) error { return s.SyncAndGrantAdmin(t.Context(), "you@example.com") },
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo()
			repo.users["you@example.com"] = fakeUser{"u1", true}
			repo.state.permissions["x.custom"] = true
			custom := fakeRole{id: "custom-1", name: "Support", isSystem: false}
			repo.state.roles["support"] = custom
			repo.state.rolePerms[custom.id] = map[string]bool{"x.custom": true, "content.read": true}
			repo.state.userRoles[[2]string{"u2", custom.id}] = true

			if err := run(NewService(repo)); err != nil {
				t.Fatal(err)
			}
			if !repo.state.permissions["x.custom"] || len(repo.state.permissions) != 24 {
				t.Fatalf("permissions = %v, want the 23 catalog names and x.custom", repo.state.permissions)
			}
			if repo.state.roles["support"] != custom || len(repo.state.roles) != 4 {
				t.Fatalf("roles = %+v", repo.state.roles)
			}
			if got := slices.Sorted(maps.Keys(repo.state.rolePerms[custom.id])); !slices.Equal(got, []string{"content.read", "x.custom"}) {
				t.Fatalf("custom role mappings = %v", got)
			}
			if !repo.state.userRoles[[2]string{"u2", custom.id}] {
				t.Fatal("custom role assignment was removed")
			}
			wantAssignments := 1
			if name == "SyncAndGrantAdmin" {
				wantAssignments = 2 // the custom assignment and u1 -> admin
			}
			if len(repo.state.userRoles) != wantAssignments {
				t.Fatalf("user_roles = %v", repo.state.userRoles)
			}
		})
	}
}

func TestSyncPermissionsAddsMissingAndReportsOrphansWithoutTouchingRoles(t *testing.T) {
	repo := newFakeRepo()
	repo.state.permissions["legacy.read"] = true
	repo.state.permissions["content.read"] = true
	res, err := NewService(repo).SyncPermissions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != len(Catalog())-1 || slices.Contains(res.Added, "content.read") {
		t.Fatalf("added = %v", res.Added)
	}
	if !slices.Equal(res.Orphaned, []string{"legacy.read"}) {
		t.Fatalf("orphaned = %v", res.Orphaned)
	}
	if len(repo.state.roles) != 0 {
		t.Fatal("SyncPermissions must not create roles")
	}
	again, _ := NewService(repo).SyncPermissions(context.Background())
	if len(again.Added) != 0 {
		t.Fatalf("second run added %v", again.Added)
	}
}
