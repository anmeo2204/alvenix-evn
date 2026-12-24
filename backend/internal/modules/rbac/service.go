package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"golang-core/backend/internal/modules/identity"
)

var (
	// ErrUserNotFound means no user has the (normalized) admin email.
	ErrUserNotFound = errors.New("rbac: user not found")
	// ErrUserInactive means the admin email belongs to an inactive user.
	ErrUserInactive = errors.New("rbac: user is inactive")
	// ErrReservedRoleName means a non-system role uses a system role name
	// (compared case-insensitively). The role is never modified.
	ErrReservedRoleName = errors.New("rbac: non-system role uses a reserved system role name")
)

// Repository runs fn in one database transaction. It commits when fn returns
// nil and rolls back on any error.
type Repository interface {
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx is the set of operations bootstrap needs inside one transaction.
type Tx interface {
	// InsertMissingPermissions adds catalog permissions that do not exist yet.
	// It never edits or deletes existing rows.
	InsertMissingPermissions(ctx context.Context, defs []PermissionDef) error
	// PermissionNames returns every name in the permissions table.
	PermissionNames(ctx context.Context) ([]string, error)
	// EnsureSystemRole creates the system role when absent and returns its id.
	// Lookup is case-insensitive. A role with that name that is not a system
	// role yields an error wrapping ErrReservedRoleName and is left untouched.
	EnsureSystemRole(ctx context.Context, name, description string) (roleID string, err error)
	// SetRolePermissions makes the role's mappings equal to exactly names.
	SetRolePermissions(ctx context.Context, roleID string, names []Permission) error
	// ActiveUserID returns the id of the user with this normalized email, or
	// ErrUserNotFound / ErrUserInactive.
	ActiveUserID(ctx context.Context, email string) (string, error)
	// GrantRole assigns the role to the user; an existing assignment is a no-op.
	GrantRole(ctx context.Context, userID, roleID string) error
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// Sync synchronizes the catalog and system roles. It never reads or writes
// user_roles.
func (s *Service) Sync(ctx context.Context) error {
	return s.repo.InTx(ctx, func(tx Tx) error {
		_, err := syncCatalog(ctx, tx)
		return err
	})
}

// SyncResult reports what SyncPermissions found: names it added to the table,
// and names in the table that no module declares any more (kept, never deleted).
type SyncResult struct{ Added, Orphaned []string }

// SyncPermissions registers the catalog (every module's declared permissions) in
// the permissions table. It never touches roles, role_permissions or user_roles.
func (s *Service) SyncPermissions(ctx context.Context) (SyncResult, error) {
	var res SyncResult
	err := s.repo.InTx(ctx, func(tx Tx) error {
		before, err := tx.PermissionNames(ctx)
		if err != nil {
			return fmt.Errorf("list permissions: %w", err)
		}
		if err := tx.InsertMissingPermissions(ctx, Catalog()); err != nil {
			return fmt.Errorf("insert permissions: %w", err)
		}
		have := map[string]bool{}
		for _, n := range before {
			have[n] = true
		}
		want := map[string]bool{}
		for _, d := range Catalog() {
			want[string(d.Name)] = true
			if !have[string(d.Name)] {
				res.Added = append(res.Added, string(d.Name))
			}
		}
		for _, n := range before {
			if !want[n] {
				res.Orphaned = append(res.Orphaned, n)
			}
		}
		slices.Sort(res.Orphaned)
		return nil
	})
	return res, err
}

// SyncAndGrantAdmin does what Sync does and then assigns the system admin role
// to the active user with adminEmail, all in one transaction. A missing or
// inactive user rolls back everything, including the synchronization.
func (s *Service) SyncAndGrantAdmin(ctx context.Context, adminEmail string) error {
	return s.repo.InTx(ctx, func(tx Tx) error {
		roleIDs, err := syncCatalog(ctx, tx)
		if err != nil {
			return err
		}
		userID, err := tx.ActiveUserID(ctx, identity.NormalizeEmail(adminEmail))
		if err != nil {
			return err
		}
		return tx.GrantRole(ctx, userID, roleIDs[RoleAdmin])
	})
}

// syncCatalog returns the system role ids by name.
func syncCatalog(ctx context.Context, tx Tx) (map[string]string, error) {
	if err := tx.InsertMissingPermissions(ctx, Catalog()); err != nil {
		return nil, fmt.Errorf("insert permissions: %w", err)
	}
	ids := map[string]string{}
	for _, role := range SystemRoles() {
		id, err := tx.EnsureSystemRole(ctx, role.Name, role.Description)
		if err != nil {
			return nil, err
		}
		if err := tx.SetRolePermissions(ctx, id, role.Permissions); err != nil {
			return nil, fmt.Errorf("sync permissions of system role %q: %w", role.Name, err)
		}
		ids[role.Name] = id
	}
	return ids, nil
}
