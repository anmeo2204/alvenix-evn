package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/rbac"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// InTx commits when fn returns nil. Any error, including a failed commit,
// leaves nothing behind: the deferred rollback is a no-op after a commit.
func (r *Repository) InTx(ctx context.Context, fn func(rbac.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := fn(&txOps{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

type txOps struct{ tx pgx.Tx }

func (t *txOps) InsertMissingPermissions(ctx context.Context, defs []rbac.PermissionDef) error {
	names := make([]string, len(defs))
	descriptions := make([]string, len(defs))
	for i, d := range defs {
		names[i], descriptions[i] = string(d.Name), d.Description
	}
	_, err := t.tx.Exec(ctx,
		`INSERT INTO permissions (name, description) SELECT * FROM unnest($1::text[], $2::text[]) ON CONFLICT (name) DO NOTHING`,
		names, descriptions)
	return err
}

func (t *txOps) PermissionNames(ctx context.Context) ([]string, error) {
	rows, err := t.tx.Query(ctx, `SELECT name FROM permissions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

func (t *txOps) EnsureSystemRole(ctx context.Context, name, description string) (string, error) {
	if _, err := t.tx.Exec(ctx,
		`INSERT INTO roles (name, description, is_system) VALUES ($1, $2, true) ON CONFLICT (lower(name)) DO NOTHING`,
		name, description); err != nil {
		return "", fmt.Errorf("insert system role %q: %w", name, err)
	}
	var id string
	var isSystem bool
	err := t.tx.QueryRow(ctx, `SELECT id::text, is_system FROM roles WHERE lower(name) = lower($1) FOR UPDATE`, name).Scan(&id, &isSystem)
	if err != nil {
		return "", fmt.Errorf("look up system role %q: %w", name, err)
	}
	if !isSystem {
		return "", fmt.Errorf("%w: %q", rbac.ErrReservedRoleName, name)
	}
	// The name is never changed; the description and updated_at only move
	// when the description actually differs.
	if _, err := t.tx.Exec(ctx,
		`UPDATE roles SET description = $2, updated_at = now() WHERE id = $1 AND description IS DISTINCT FROM $2`,
		id, description); err != nil {
		return "", fmt.Errorf("refresh system role %q: %w", name, err)
	}
	return id, nil
}

func (t *txOps) SetRolePermissions(ctx context.Context, roleID string, names []rbac.Permission) error {
	list := make([]string, len(names))
	for i, n := range names {
		list[i] = string(n)
	}
	if _, err := t.tx.Exec(ctx,
		`INSERT INTO role_permissions (role_id, permission_id)
		 SELECT $1::uuid, p.id FROM permissions p WHERE p.name = ANY($2::text[])
		 ON CONFLICT DO NOTHING`, roleID, list); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx,
		`DELETE FROM role_permissions rp USING permissions p
		 WHERE rp.role_id = $1::uuid AND rp.permission_id = p.id AND NOT (p.name = ANY($2::text[]))`, roleID, list)
	return err
}

func (t *txOps) ActiveUserID(ctx context.Context, email string) (string, error) {
	var id string
	var active bool
	// FOR SHARE keeps the user from being deactivated before commit.
	err := t.tx.QueryRow(ctx, `SELECT id::text, active FROM users WHERE email = $1 FOR SHARE`, email).Scan(&id, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", rbac.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("look up user: %w", err)
	}
	if !active {
		return "", rbac.ErrUserInactive
	}
	return id, nil
}

func (t *txOps) GrantRole(ctx context.Context, userID, roleID string) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, roleID)
	return err
}

// userHasPermissionSQL is the live permission check. $3 is the developer role
// name: holding it allows the permission with no role_permissions row.
const userHasPermissionSQL = `SELECT EXISTS (
		   SELECT 1 FROM user_roles ur
		   JOIN roles r ON r.id = ur.role_id
		   WHERE ur.user_id = $1::uuid AND lower(r.name) = lower($3)
		) OR EXISTS (
		   SELECT 1 FROM user_roles ur
		   JOIN role_permissions rp ON rp.role_id = ur.role_id
		   JOIN permissions p ON p.id = rp.permission_id
		   WHERE ur.user_id = $1::uuid AND p.name = $2)`

// UserHasPermission runs one query over the live tables on every call. A
// malformed user id is a database error (22P02) and is returned, not hidden.
func (r *Repository) UserHasPermission(ctx context.Context, userID string, name rbac.Permission) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, userHasPermissionSQL, userID, string(name), rbac.RoleDeveloper).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("query user permission: %w", err)
	}
	return ok, nil
}
