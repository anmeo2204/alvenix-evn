package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/identity/managementpg"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/shared/apperror"
)

// InManagementTx commits when fn returns nil. Any error, including a failed
// commit, leaves nothing behind: the deferred rollback is a no-op after a
// commit. It uses the default READ COMMITTED level; correctness under
// concurrency comes from the row locks the management service takes.
func (r *Repository) InManagementTx(ctx context.Context, fn func(management.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := fn(&managementTx{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

type managementTx struct{ tx pgx.Tx }

// roleSelect reads roles with their permissions in one query. Names are sorted
// with the C collation so the order is byte-wise and independent of the
// database locale. A role without permissions gets {} instead of NULL.
const roleSelect = `
SELECT r.id::text, r.name, COALESCE(r.description, ''), r.is_system,
       COALESCE(array_agg(p.name::text ORDER BY p.name COLLATE "C") FILTER (WHERE p.name IS NOT NULL), '{}'::text[]),
       r.created_at, r.updated_at
FROM roles r
LEFT JOIN role_permissions rp ON rp.role_id = r.id
LEFT JOIN permissions p ON p.id = rp.permission_id`

const roleGroupOrder = `
GROUP BY r.id
ORDER BY r.name COLLATE "C", r.id`

func (t *managementTx) queryRoles(ctx context.Context, where string, args ...any) ([]management.Role, error) {
	rows, err := t.tx.Query(ctx, roleSelect+where+roleGroupOrder, args...)
	if err != nil {
		return nil, fmt.Errorf("query roles: %w", err)
	}
	defer rows.Close()
	roles := []management.Role{}
	for rows.Next() {
		var role management.Role
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.Permissions, &role.CreatedAt, &role.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		if role.Permissions == nil {
			role.Permissions = []string{}
		}
		role.CreatedAt, role.UpdatedAt = role.CreatedAt.UTC(), role.UpdatedAt.UTC()
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read roles: %w", err)
	}
	return roles, nil
}

func (t *managementTx) ListRoles(ctx context.Context) ([]management.Role, error) {
	return t.queryRoles(ctx, "")
}

func (t *managementTx) RoleByID(ctx context.Context, id string) (management.Role, error) {
	roles, err := t.queryRoles(ctx, ` WHERE r.id = $1::uuid`, id)
	if err != nil {
		return management.Role{}, err
	}
	if len(roles) == 0 {
		return management.Role{}, management.ErrRoleNotFound
	}
	return roles[0], nil
}

func (t *managementTx) UserRoles(ctx context.Context, userID string) ([]management.Role, error) {
	return t.queryRoles(ctx, ` WHERE r.id IN (SELECT ur.role_id FROM user_roles ur WHERE ur.user_id = $1::uuid)`, userID)
}

func (t *managementTx) UserExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	if err := t.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1::uuid)`, id).Scan(&ok); err != nil {
		return false, fmt.Errorf("check user: %w", err)
	}
	return ok, nil
}

func (t *managementTx) LockRole(ctx context.Context, id string) (bool, error) {
	var isSystem bool
	err := t.tx.QueryRow(ctx, `SELECT (is_system OR lower(name)='developer') FROM roles WHERE id = $1::uuid FOR UPDATE`, id).Scan(&isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, management.ErrRoleNotFound
	}
	if err != nil {
		return false, fmt.Errorf("lock role: %w", err)
	}
	return isSystem, nil
}

// nameTaken recognizes a violation of the case-insensitive unique index on
// roles.name.
func nameTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "roles_name_lower_key"
}

func (t *managementTx) InsertRole(ctx context.Context, name, description string) (string, error) {
	var id string
	err := t.tx.QueryRow(ctx,
		`INSERT INTO roles (name, description, is_system) VALUES ($1, $2, false) RETURNING id::text`,
		name, description).Scan(&id)
	if nameTaken(err) {
		return "", fmt.Errorf("insert role: %w", management.ErrNameTaken)
	}
	if err != nil {
		return "", fmt.Errorf("insert role: %w", err)
	}
	return id, nil
}

func (t *managementTx) UpdateRole(ctx context.Context, id string, name, description *string) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE roles SET name = COALESCE($2::text, name), description = COALESCE($3::text, description), updated_at = now()
		 WHERE id = $1::uuid AND NOT is_system`, id, name, description)
	if nameTaken(err) {
		return fmt.Errorf("update role: %w", management.ErrNameTaken)
	}
	if err != nil {
		return fmt.Errorf("update role: %w", err)
	}
	return nil
}

func (t *managementTx) RoleAssigned(ctx context.Context, roleID string) (bool, error) {
	var ok bool
	if err := t.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_roles WHERE role_id = $1::uuid)`, roleID).Scan(&ok); err != nil {
		return false, fmt.Errorf("check role assignment: %w", err)
	}
	return ok, nil
}

func (t *managementTx) DeleteRole(ctx context.Context, id string) error {
	if _, err := t.tx.Exec(ctx, `DELETE FROM roles WHERE id = $1::uuid AND NOT is_system`, id); err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	return nil
}

func (t *managementTx) HasRole(ctx context.Context, userID, roleID string) (bool, error) {
	var ok bool
	err := t.tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1::uuid AND role_id = $2::uuid)`,
		userID, roleID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check user role: %w", err)
	}
	return ok, nil
}

func (t *managementTx) ReplaceRolePermissions(ctx context.Context, roleID string, names []string) error {
	if names == nil {
		// A nil slice would be sent as NULL and make NOT (x = ANY(NULL)) match nothing.
		names = []string{}
	}
	var found int
	if err := t.tx.QueryRow(ctx, `SELECT count(*) FROM permissions WHERE name = ANY($1::text[])`, names).Scan(&found); err != nil {
		return fmt.Errorf("count permissions: %w", err)
	}
	if found != len(names) {
		return management.ErrPermissionMissing
	}
	if _, err := t.tx.Exec(ctx,
		`INSERT INTO role_permissions (role_id, permission_id)
		 SELECT $1::uuid, p.id FROM permissions p WHERE p.name = ANY($2::text[])
		 ON CONFLICT DO NOTHING`, roleID, names); err != nil {
		return fmt.Errorf("insert role permissions: %w", err)
	}
	if _, err := t.tx.Exec(ctx,
		`DELETE FROM role_permissions rp USING permissions p
		 WHERE rp.role_id = $1::uuid AND rp.permission_id = p.id AND NOT (p.name = ANY($2::text[]))`, roleID, names); err != nil {
		return fmt.Errorf("delete role permissions: %w", err)
	}
	return nil
}

func (t *managementTx) LockAdminRole(ctx context.Context) (string, error) {
	var id string
	err := t.tx.QueryRow(ctx, `SELECT id::text FROM roles WHERE is_system AND lower(name) = 'admin' FOR UPDATE`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.New(apperror.Conflict, "Administration is not initialized", nil)
	}
	if err != nil {
		return "", fmt.Errorf("lock admin role: %w", err)
	}
	return id, nil
}

func (t *managementTx) LockUser(ctx context.Context, id string) error {
	var locked string
	err := t.tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1::uuid FOR UPDATE`, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return management.ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("lock user: %w", err)
	}
	return nil
}

func (t *managementTx) LockRoles(ctx context.Context, ids []string) (int, error) {
	if ids == nil {
		ids = []string{}
	}
	// Ordered by id so concurrent transactions lock the same rows in the same order.
	rows, err := t.tx.Query(ctx,
		`SELECT roles.id::text FROM roles WHERE roles.id = ANY($1::text[]::uuid[]) ORDER BY roles.id FOR UPDATE`, ids)
	if err != nil {
		return 0, fmt.Errorf("lock roles: %w", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("lock roles: %w", err)
	}
	return n, nil
}

// HasPermission uses the same query as Repository.UserHasPermission, inside the
// management transaction, including the developer-role bypass.
func (t *managementTx) HasPermission(ctx context.Context, userID string, p rbac.Permission) (bool, error) {
	var ok bool
	err := t.tx.QueryRow(ctx, userHasPermissionSQL, userID, string(p), rbac.RoleDeveloper).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("query user permission: %w", err)
	}
	return ok, nil
}

func (t *managementTx) ReplaceUserRoles(ctx context.Context, userID string, roleIDs []string) error {
	if roleIDs == nil {
		roleIDs = []string{}
	}
	if _, err := t.tx.Exec(ctx,
		`DELETE FROM user_roles WHERE user_id = $1::uuid AND NOT (role_id = ANY($2::text[]::uuid[]))`,
		userID, roleIDs); err != nil {
		return fmt.Errorf("delete user roles: %w", err)
	}
	if _, err := t.tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id)
		 SELECT $1::uuid, x.role_id FROM unnest($2::text[]::uuid[]) AS x(role_id)
		 ON CONFLICT DO NOTHING`,
		userID, roleIDs); err != nil {
		return fmt.Errorf("insert user roles: %w", err)
	}
	return nil
}

func (t *managementTx) ActiveAdminCount(ctx context.Context) (int, error) {
	var n int
	err := t.tx.QueryRow(ctx,
		`SELECT count(*) FROM user_roles ur
		 JOIN roles r ON r.id = ur.role_id
		 JOIN users u ON u.id = ur.user_id
		 WHERE r.is_system AND lower(r.name) = 'admin' AND u.active`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count active admins: %w", err)
	}
	return n, nil
}

// InMutationTx uses the same serialization and actor-validation protocol as
// account writes. Read-only transactions do not require a principal.
func (r *Repository) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(management.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	names := make([]string, len(permissions))
	for i, p := range permissions {
		names[i] = string(p)
	}
	if err = managementpg.Lock(ctx, tx, target, names...); err != nil {
		return err
	}
	if err = fn(&managementTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
