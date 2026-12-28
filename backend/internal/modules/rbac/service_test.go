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

func TestGrantDeveloperNormalizesEmailCreatesRoleOnceAndGrantsOnlyThatUser(t *testing.T) {
	repo := newFakeRepo()
	repo.users["you@example.com"] = fakeUser{"u1", true}
	repo.users["other@example.com"] = fakeUser{"u2", true}
	service := NewService(repo)
	for range 2 {
		if err := service.GrantDeveloper(t.Context(), "  You@Example.COM "); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"you@example.com", "you@example.com"}; !slices.Equal(repo.lookedUp, want) {
		t.Fatalf("repository saw emails %q, want %q", repo.lookedUp, want)
	}
	dev := repo.state.roles[RoleDeveloper]
	if len(repo.state.roles) != 1 || !dev.isSystem {
		t.Fatalf("roles = %+v", repo.state.roles)
	}
	if len(repo.state.userRoles) != 1 || !repo.state.userRoles[[2]string{"u1", dev.id}] {
		t.Fatalf("user_roles = %v", repo.state.userRoles)
	}
	if len(repo.state.permissions) != 0 {
		t.Fatal("GrantDeveloper must not touch permissions")
	}
}

func TestGrantDeveloperFailuresRollBack(t *testing.T) {
	for name, tc := range map[string]struct {
		email string
		want  error
	}{
		"unknown":  {"nobody@example.com", ErrUserNotFound},
		"inactive": {"Gone@Example.com", ErrUserInactive},
		"blank":    {"   ", ErrUserNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo()
			repo.users["gone@example.com"] = fakeUser{"u1", false}
			err := NewService(repo).GrantDeveloper(t.Context(), tc.email)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if repo.commitCalled != 0 || len(repo.state.roles) != 0 || len(repo.state.userRoles) != 0 || repo.grants != 0 {
				t.Fatalf("state leaked after failure: %+v", repo.state)
			}
		})
	}
}

func TestGrantDeveloperRefusesACustomRoleNamedDeveloper(t *testing.T) {
	repo := newFakeRepo()
	repo.users["you@example.com"] = fakeUser{"u1", true}
	custom := fakeRole{id: "custom-1", name: "Developer", isSystem: false}
	repo.state.roles["developer"] = custom
	err := NewService(repo).GrantDeveloper(t.Context(), "you@example.com")
	if !errors.Is(err, ErrReservedRoleName) {
		t.Fatalf("error = %v", err)
	}
	if repo.state.roles["developer"] != custom || len(repo.state.userRoles) != 0 {
		t.Fatalf("state changed: %+v", repo.state)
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
