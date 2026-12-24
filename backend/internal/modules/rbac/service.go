package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"golang-core/backend/internal/modules/identity"
)

var (
	// ErrUserNotFound means no user has the (normalized) email.
	ErrUserNotFound = errors.New("rbac: user not found")
	// ErrUserInactive means the email belongs to an inactive user.
	ErrUserInactive = errors.New("rbac: user is inactive")
	// ErrReservedRoleName means a non-system role is named developer
	// (compared case-insensitively). The role is never modified.
	ErrReservedRoleName = errors.New("rbac: non-system role uses the reserved developer name")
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
	// ActiveUserID returns the id of the user with this normalized email, or
	// ErrUserNotFound / ErrUserInactive.
	ActiveUserID(ctx context.Context, email string) (string, error)
	// GrantRole assigns the role to the user; an existing assignment is a no-op.
	GrantRole(ctx context.Context, userID, roleID string) error
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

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

// GrantDeveloper ensures the developer system role exists and assigns it to the
// active user with email, in one transaction. A missing or inactive user rolls
// back everything. It is how a deployment gets its first privileged account.
func (s *Service) GrantDeveloper(ctx context.Context, email string) error {
	return s.repo.InTx(ctx, func(tx Tx) error {
		roleID, err := tx.EnsureSystemRole(ctx, RoleDeveloper, "Full access without a permission mapping")
		if err != nil {
			return err
		}
		userID, err := tx.ActiveUserID(ctx, identity.NormalizeEmail(email))
		if err != nil {
			return err
		}
		return tx.GrantRole(ctx, userID, roleID)
	})
}
