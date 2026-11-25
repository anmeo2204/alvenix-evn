package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
)

// mgmtDB is a handwritten in-memory Repository. InManagementTx restores the
// state of every earlier call when fn fails, which models a rollback, and
// records the transaction operations in calls (the record survives rollback).
type mgmtDB struct {
	roles     map[string]management.Role
	users     map[string]bool // user id -> active
	userRoles map[string]map[string]bool
	nextID    int
	clock     time.Time

	calls          []string
	writes         int  // write operations that reached the transaction
	catalogMissing bool // ReplaceRolePermissions fails as if bootstrap had not run
}

func mgmtUID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// newMgmtDB seeds the three system roles with the real matrix, in the order
// admin, editor, viewer (ids mgmtUID(1..3)).
func newMgmtDB() *mgmtDB {
	db := &mgmtDB{
		roles: map[string]management.Role{}, users: map[string]bool{}, userRoles: map[string]map[string]bool{},
		nextID: 100, clock: time.Date(2026, 11, 17, 8, 0, 0, 0, time.UTC),
	}
	for i, r := range rbac.SystemRoles() {
		names := make([]string, len(r.Permissions))
		for j, p := range r.Permissions {
			names[j] = string(p)
		}
		slices.Sort(names)
		db.roles[mgmtUID(i+1)] = management.Role{ID: mgmtUID(i + 1), Name: r.Name, Description: r.Description, IsSystem: true,
			Permissions: names, CreatedAt: db.clock, UpdatedAt: db.clock}
	}
	return db
}

const (
	mgmtAdminRole  = "00000000-0000-4000-8000-000000000001"
	mgmtEditorRole = "00000000-0000-4000-8000-000000000002"
	mgmtViewerRole = "00000000-0000-4000-8000-000000000003"
)

func (db *mgmtDB) addUser(n int, active bool, roles ...string) string {
	id := mgmtUID(1000 + n)
	db.users[id] = active
	db.userRoles[id] = map[string]bool{}
	for _, r := range roles {
		db.userRoles[id][r] = true
	}
	return id
}

func (db *mgmtDB) addRole(name string, perms ...string) string {
	db.nextID++
	id := mgmtUID(db.nextID)
	slices.Sort(perms)
	db.roles[id] = management.Role{ID: id, Name: name, Permissions: perms, CreatedAt: db.clock, UpdatedAt: db.clock}
	return id
}

func (db *mgmtDB) snapshot() *mgmtDB {
	cp := *db
	cp.roles = map[string]management.Role{}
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

func (db *mgmtDB) InManagementTx(_ context.Context, fn func(management.Tx) error) error {
	before := db.snapshot()
	if err := fn(db); err != nil {
		calls, writes := db.calls, db.writes
		*db = *before
		db.calls, db.writes = calls, writes
		return err
	}
	return nil
}

func (db *mgmtDB) record(call string) { db.calls = append(db.calls, call) }

func (db *mgmtDB) sorted(roles []management.Role) []management.Role {
	out := slices.Clone(roles)
	slices.SortFunc(out, func(a, b management.Role) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (db *mgmtDB) ListRoles(context.Context) ([]management.Role, error) {
	db.record("ListRoles")
	var out []management.Role
	for _, r := range db.roles {
		out = append(out, r)
	}
	return db.sorted(out), nil
}

func (db *mgmtDB) RoleByID(_ context.Context, id string) (management.Role, error) {
	db.record("RoleByID")
	if r, ok := db.roles[id]; ok {
		return r, nil
	}
	return management.Role{}, management.ErrRoleNotFound
}

func (db *mgmtDB) UserExists(_ context.Context, id string) (bool, error) {
	db.record("UserExists")
	_, ok := db.users[id]
	return ok, nil
}

func (db *mgmtDB) UserRoles(_ context.Context, userID string) ([]management.Role, error) {
	db.record("UserRoles")
	var out []management.Role
	for id := range db.userRoles[userID] {
		out = append(out, db.roles[id])
	}
	return db.sorted(out), nil
}

func (db *mgmtDB) LockRole(_ context.Context, id string) (bool, error) {
	db.record("LockRole")
	r, ok := db.roles[id]
	if !ok {
		return false, management.ErrRoleNotFound
	}
	return r.IsSystem, nil
}

func (db *mgmtDB) taken(name, except string) bool {
	for id, r := range db.roles {
		if id != except && strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func (db *mgmtDB) InsertRole(_ context.Context, name, description string) (string, error) {
	db.record("InsertRole")
	db.writes++
	if db.taken(name, "") {
		return "", management.ErrNameTaken
	}
	db.nextID++
	id := mgmtUID(db.nextID)
	db.roles[id] = management.Role{ID: id, Name: name, Description: description, Permissions: []string{}, CreatedAt: db.clock, UpdatedAt: db.clock}
	return id, nil
}

func (db *mgmtDB) UpdateRole(_ context.Context, id string, name, description *string) error {
	db.record("UpdateRole")
	db.writes++
	r := db.roles[id]
	if name != nil {
		if db.taken(*name, id) {
			return management.ErrNameTaken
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

func (db *mgmtDB) RoleAssigned(_ context.Context, roleID string) (bool, error) {
	db.record("RoleAssigned")
	for _, m := range db.userRoles {
		if m[roleID] {
			return true, nil
		}
	}
	return false, nil
}

func (db *mgmtDB) DeleteRole(_ context.Context, id string) error {
	db.record("DeleteRole")
	db.writes++
	delete(db.roles, id)
	return nil
}

func (db *mgmtDB) HasRole(_ context.Context, userID, roleID string) (bool, error) {
	db.record("HasRole")
	return db.userRoles[userID][roleID], nil
}

func (db *mgmtDB) ReplaceRolePermissions(_ context.Context, roleID string, names []string) error {
	db.record("ReplaceRolePermissions")
	db.writes++
	r := db.roles[roleID]
	// Write first, then fail, so a missing rollback would show.
	r.Permissions = append([]string{}, names...)
	slices.Sort(r.Permissions)
	db.roles[roleID] = r
	if db.catalogMissing {
		return management.ErrPermissionMissing
	}
	return nil
}

func (db *mgmtDB) LockAdminRole(context.Context) (string, error) {
	db.record("LockAdminRole")
	for id, r := range db.roles {
		if r.IsSystem && strings.EqualFold(r.Name, "admin") {
			return id, nil
		}
	}
	return "", nil
}

func (db *mgmtDB) LockUser(_ context.Context, id string) error {
	db.record("LockUser")
	if _, ok := db.users[id]; !ok {
		return management.ErrUserNotFound
	}
	return nil
}

func (db *mgmtDB) LockRoles(_ context.Context, ids []string) (int, error) {
	db.record("LockRoles")
	n := 0
	for _, id := range ids {
		if _, ok := db.roles[id]; ok {
			n++
		}
	}
	return n, nil
}

func (db *mgmtDB) HasPermission(_ context.Context, userID string, p rbac.Permission) (bool, error) {
	db.record("HasPermission")
	for roleID := range db.userRoles[userID] {
		if slices.Contains(db.roles[roleID].Permissions, string(p)) {
			return true, nil
		}
	}
	return false, nil
}

func (db *mgmtDB) ReplaceUserRoles(_ context.Context, userID string, roleIDs []string) error {
	db.record("ReplaceUserRoles")
	db.writes++
	m := map[string]bool{}
	for _, id := range roleIDs {
		m[id] = true
	}
	db.userRoles[userID] = m
	return nil
}

func (db *mgmtDB) ActiveAdminCount(context.Context) (int, error) {
	db.record("ActiveAdminCount")
	// The admin role is the system role named admin, so a test may re-key it.
	adminID := mgmtAdminRole
	for id, r := range db.roles {
		if r.IsSystem && strings.EqualFold(r.Name, "admin") {
			adminID = id
		}
	}
	n := 0
	for user, roles := range db.userRoles {
		if db.users[user] && roles[adminID] {
			n++
		}
	}
	return n, nil
}

// mgmtFailingRepo returns err from every transaction.
type mgmtFailingRepo struct{ err error }

func (f mgmtFailingRepo) InManagementTx(context.Context, func(management.Tx) error) error {
	return f.err
}

var mgmtErrDriver = errors.New("SECRET-DRIVER-TEXT select password_hash from users")

func (db *mgmtDB) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(management.Tx) error) error {
	return db.InManagementTx(ctx, fn)
}

func (f mgmtFailingRepo) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(management.Tx) error) error {
	return f.err
}
