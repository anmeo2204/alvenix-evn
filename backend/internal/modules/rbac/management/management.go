// Package management holds the RBAC management rules: role CRUD, replacing a
// role's permissions and replacing a user's roles with last-admin protection.
// It does not import Gin or any HTTP code. Every state-dependent rule runs in
// one repository transaction, serialized by PostgreSQL row locks only.
package management

import (
	"context"
	"errors"
	"time"

	"golang-core/backend/internal/modules/rbac"
)

var (
	// ErrRoleNotFound means no role has the id.
	ErrRoleNotFound = errors.New("management: role not found")
	// ErrUserNotFound means no user has the id.
	ErrUserNotFound = errors.New("management: user not found")
	// ErrNameTaken means another role already uses the name, ignoring case.
	ErrNameTaken = errors.New("management: role name already in use")
	// ErrPermissionMissing means a catalog permission has no database row, so
	// bootstrap has not run. Management never creates permissions.
	ErrPermissionMissing = errors.New("management: catalog permission is missing from the database")
)

// Role is a role with its permission names sorted alphabetically.
type Role struct {
	ID          string
	Name        string
	Description string
	IsSystem    bool
	Permissions []string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// PermissionItem is one catalog entry as the API lists it.
type PermissionItem struct {
	Name        string
	Description string
}

// Repository runs fn in one database transaction. It commits when fn returns
// nil and rolls back on any error. The name differs from the bootstrap
// rbac.Repository.InTx because one PostgreSQL type implements both.
type Repository interface {
	InManagementTx(ctx context.Context, fn func(Tx) error) error
	InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(Tx) error) error
}

// Tx is the set of operations the service needs inside one transaction. Ids
// are lower-case UUID strings.
type Tx interface {
	// ListRoles returns every role sorted by name (byte order), then id.
	ListRoles(ctx context.Context) ([]Role, error)
	// RoleByID returns the role or ErrRoleNotFound.
	RoleByID(ctx context.Context, id string) (Role, error)
	// UserExists reports whether the user exists.
	UserExists(ctx context.Context, id string) (bool, error)
	// UserRoles returns the roles of the user sorted by name, then id.
	UserRoles(ctx context.Context, userID string) ([]Role, error)

	// LockRole locks the role row FOR UPDATE and returns is_system, or
	// ErrRoleNotFound.
	LockRole(ctx context.Context, id string) (isSystem bool, err error)
	// InsertRole creates a custom role. ErrNameTaken on a duplicate name.
	InsertRole(ctx context.Context, name, description string) (id string, err error)
	// UpdateRole sets the non-nil fields and updated_at. ErrNameTaken on a
	// duplicate name.
	UpdateRole(ctx context.Context, id string, name, description *string) error
	// RoleAssigned reports whether any user holds the role.
	RoleAssigned(ctx context.Context, roleID string) (bool, error)
	// DeleteRole deletes the role; its permission mappings cascade.
	DeleteRole(ctx context.Context, id string) error
	// HasRole reports whether the user holds the role.
	HasRole(ctx context.Context, userID, roleID string) (bool, error)
	// ReplaceRolePermissions makes the role's mappings equal to exactly names.
	// A name without a permissions row yields ErrPermissionMissing.
	ReplaceRolePermissions(ctx context.Context, roleID string, names []string) error

	// LockAdminRole locks the system admin role FOR UPDATE and returns its id,
	// or a configuration conflict when it does not exist. Every mutation takes this lock
	// first, which serializes the last-admin check.
	LockAdminRole(ctx context.Context) (adminID string, err error)
	// LockUser locks the user FOR UPDATE, or returns ErrUserNotFound.
	LockUser(ctx context.Context, id string) error
	// LockRoles locks the existing roles among ids FOR UPDATE and returns how
	// many exist.
	LockRoles(ctx context.Context, ids []string) (found int, err error)
	// HasPermission reports whether the user holds the permission through any
	// role, reading the live tables inside this transaction.
	HasPermission(ctx context.Context, userID string, p rbac.Permission) (bool, error)
	// ReplaceUserRoles makes the user's roles equal to exactly roleIDs.
	ReplaceUserRoles(ctx context.Context, userID string, roleIDs []string) error
	// ActiveAdminCount counts active users holding the system admin role.
	ActiveAdminCount(ctx context.Context) (int, error)
}
