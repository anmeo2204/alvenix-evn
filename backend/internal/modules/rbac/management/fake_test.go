package management

import (
	"context"
	"errors"
	"fmt"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"slices"
	"strings"
	"time"

	"golang-core/backend/internal/modules/rbac"
)

// fakeDB is a handwritten in-memory Repository. InManagementTx restores the
// state of every earlier call when fn fails, which models a rollback, and
// records the transaction operations in calls (the record survives rollback).
type fakeDB struct {
	roles     map[string]Role
	scoped    bool            // IsDeveloper answers from roles instead of always true
	users     map[string]bool // user id -> active
	userRoles map[string]map[string]bool
	nextID    int
	clock     time.Time

	calls          []string
	writes         int  // write operations that reached the transaction
	catalogMissing bool // ReplaceRolePermissions fails as if bootstrap had not run
}

func uid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// newFakeDB seeds the three system roles with the real matrix, in the order
// admin, editor, viewer (ids uid(1..3)).
func newFakeDB() *fakeDB {
	db := &fakeDB{
		roles: map[string]Role{}, users: map[string]bool{}, userRoles: map[string]map[string]bool{},
		nextID: 100, clock: time.Date(2026, 11, 17, 8, 0, 0, 0, time.UTC),
	}
	for i, r := range rbactest.Roles() {
		names := make([]string, len(r.Permissions))
		for j, p := range r.Permissions {
			names[j] = string(p)
		}
		slices.Sort(names)
		db.roles[uid(i+1)] = Role{ID: uid(i + 1), Name: r.Name, Description: r.Description, IsSystem: true,
			Permissions: names, CreatedAt: db.clock, UpdatedAt: db.clock}
	}
	return db
}

const (
	adminRole  = "00000000-0000-4000-8000-000000000001"
	editorRole = "00000000-0000-4000-8000-000000000002"
	viewerRole = "00000000-0000-4000-8000-000000000003"
)

func (db *fakeDB) addUser(n int, active bool, roles ...string) string {
	id := uid(1000 + n)
	db.users[id] = active
	db.userRoles[id] = map[string]bool{}
	for _, r := range roles {
		db.userRoles[id][r] = true
	}
	return id
}

func (db *fakeDB) addRole(name string, perms ...string) string {
	db.nextID++
	id := uid(db.nextID)
	slices.Sort(perms)
	db.roles[id] = Role{ID: id, Name: name, Permissions: perms, CreatedAt: db.clock, UpdatedAt: db.clock}
	return id
}

func (db *fakeDB) snapshot() *fakeDB {
	cp := *db
	cp.roles = map[string]Role{}
	for id, r := range db.roles {
		r.Permissions = slices.Clone(r.Permissions)
		cp.roles[id] = r
	}
	cp.users = map[string]bool{}
	for id, a := range db.users {
		cp.users[id] = a
	}
	cp.userRoles = map[string]map[string]bool{}
	for u, m := range db.userRoles {
		cp.userRoles[u] = map[string]bool{}
		for r := range m {
			cp.userRoles[u][r] = true
		}
	}
	return &cp
}

func (db *fakeDB) InManagementTx(_ context.Context, fn func(Tx) error) error {
	before := db.snapshot()
	if err := fn(db); err != nil {
		calls, writes := db.calls, db.writes
		*db = *before
		db.calls, db.writes = calls, writes
		return err
	}
	return nil
}

func (db *fakeDB) record(call string) { db.calls = append(db.calls, call) }

func (db *fakeDB) sorted(roles []Role) []Role {
	out := slices.Clone(roles)
	slices.SortFunc(out, func(a, b Role) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (db *fakeDB) ListRoles(context.Context) ([]Role, error) {
	db.record("ListRoles")
	var out []Role
	for _, r := range db.roles {
		out = append(out, r)
	}
	return db.sorted(out), nil
}

func (db *fakeDB) RoleByID(_ context.Context, id string) (Role, error) {
	db.record("RoleByID")
	if r, ok := db.roles[id]; ok {
		return r, nil
	}
	return Role{}, ErrRoleNotFound
}

func (db *fakeDB) UserExists(_ context.Context, id string) (bool, error) {
	db.record("UserExists")
	_, ok := db.users[id]
	return ok, nil
}

func (db *fakeDB) UserRoles(_ context.Context, userID string) ([]Role, error) {
	db.record("UserRoles")
	var out []Role
	for id := range db.userRoles[userID] {
		out = append(out, db.roles[id])
	}
	return db.sorted(out), nil
}

func (db *fakeDB) LockRole(_ context.Context, id string) (bool, error) {
	db.record("LockRole")
	r, ok := db.roles[id]
	if !ok {
		return false, ErrRoleNotFound
	}
	return r.IsSystem, nil
}

func (db *fakeDB) taken(name, except string) bool {
	for id, r := range db.roles {
		if id != except && strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func (db *fakeDB) InsertRole(_ context.Context, name, description string) (string, error) {
	db.record("InsertRole")
	db.writes++
	if db.taken(name, "") {
		return "", ErrNameTaken
	}
	db.nextID++
	id := uid(db.nextID)
	db.roles[id] = Role{ID: id, Name: name, Description: description, Permissions: []string{}, CreatedAt: db.clock, UpdatedAt: db.clock}
	return id, nil
}

func (db *fakeDB) UpdateRole(_ context.Context, id string, name, description *string) error {
	db.record("UpdateRole")
	db.writes++
	r := db.roles[id]
	if name != nil {
		if db.taken(*name, id) {
			return ErrNameTaken
		}
		r.Name = *name
	}
	if description != nil {
		r.Description = *description
	}
	r.UpdatedAt = r.UpdatedAt.Add(time.Hour)
	db.roles[id] = r
	return nil
}

func (db *fakeDB) RoleAssigned(_ context.Context, roleID string) (bool, error) {
	db.record("RoleAssigned")
	for _, m := range db.userRoles {
		if m[roleID] {
			return true, nil
		}
	}
	return false, nil
}

func (db *fakeDB) DeleteRole(_ context.Context, id string) error {
	db.record("DeleteRole")
	db.writes++
	delete(db.roles, id)
	return nil
}

func (db *fakeDB) HasRole(_ context.Context, userID, roleID string) (bool, error) {
	db.record("HasRole")
	return db.userRoles[userID][roleID], nil
}

func (db *fakeDB) ReplaceRolePermissions(_ context.Context, roleID string, names []string) error {
	db.record("ReplaceRolePermissions")
	db.writes++
	r := db.roles[roleID]
	// Write first, then fail, so a missing rollback would show.
	r.Permissions = append([]string{}, names...)
	slices.Sort(r.Permissions)
	db.roles[roleID] = r
	if db.catalogMissing {
		return ErrPermissionMissing
	}
	return nil
}

func (db *fakeDB) LockUser(_ context.Context, id string) error {
	db.record("LockUser")
	if _, ok := db.users[id]; !ok {
		return ErrUserNotFound
	}
	return nil
}

func (db *fakeDB) LockRoles(_ context.Context, ids []string) (int, error) {
	db.record("LockRoles")
	n := 0
	for _, id := range ids {
		if _, ok := db.roles[id]; ok {
			n++
		}
	}
	return n, nil
}

func (db *fakeDB) HasPermission(_ context.Context, userID string, p rbac.Permission) (bool, error) {
	db.record("HasPermission")
	for roleID := range db.userRoles[userID] {
		if slices.Contains(db.roles[roleID].Permissions, string(p)) {
			return true, nil
		}
	}
	return false, nil
}

func (db *fakeDB) ReplaceUserRoles(_ context.Context, userID string, roleIDs []string) error {
	db.record("ReplaceUserRoles")
	db.writes++
	m := map[string]bool{}
	for _, id := range roleIDs {
		m[id] = true
	}
	db.userRoles[userID] = m
	return nil
}

// failingRepo returns err from every transaction.
type failingRepo struct{ err error }

func (f failingRepo) InManagementTx(context.Context, func(Tx) error) error { return f.err }

var errDriver = errors.New("SECRET-DRIVER-TEXT select password_hash from users")

func (db *fakeDB) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(Tx) error) error {
	return db.InManagementTx(ctx, fn)
}

func (f failingRepo) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(Tx) error) error {
	return f.err
}

// IsDeveloper treats every actor as developer unless scoped is set, so tests of
// other rules run unrestricted; scope tests set scoped and grant real roles.
func (db *fakeDB) IsDeveloper(_ context.Context, userID string) (bool, error) {
	db.record("IsDeveloper")
	if !db.scoped {
		return true, nil
	}
	for roleID := range db.userRoles[userID] {
		if strings.EqualFold(db.roles[roleID].Name, rbac.RoleDeveloper) {
			return true, nil
		}
	}
	return false, nil
}
