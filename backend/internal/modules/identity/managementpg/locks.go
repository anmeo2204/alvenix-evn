// Package managementpg owns the common administration writer lock protocol.
package managementpg

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/shared/apperror"
)

// Lock serializes management writers, locks distinct actor/target users in UUID
// order and revalidates authority after all waits. Ordinary logout linearizes
// against the session check here. Bootstrap/seed require quiesced writers.
func Lock(ctx context.Context, tx pgx.Tx, target string, permissions ...string) error {
	var admin string
	err := tx.QueryRow(ctx, `SELECT id::text FROM roles WHERE is_system AND lower(name)='admin' FOR UPDATE`).Scan(&admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.Conflict, "Administration is not initialized", nil)
	}
	if err != nil {
		return err
	}
	p, ok := identity.PrincipalFromContext(ctx)
	if !ok {
		return apperror.New(apperror.Unauthorized, "Invalid credentials or session", nil)
	}
	ids := []string{p.User.ID}
	if target != "" && target != p.User.ID {
		ids = append(ids, target)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var locked string
		err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id=$1::uuid FOR UPDATE`, id).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			if id == p.User.ID {
				return apperror.New(apperror.Unauthorized, "Invalid credentials or session", nil)
			}
			continue
		}
		if err != nil {
			return err
		}
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s JOIN users u ON u.id=s.user_id WHERE u.id=$1::uuid AND u.active AND s.token_hash=$2 AND s.expires_at>clock_timestamp())`, p.User.ID, p.SessionHash[:]).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return apperror.New(apperror.Unauthorized, "Invalid credentials or session", nil)
	}
	for _, permission := range permissions {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid AND lower(r.name)='developer') OR EXISTS(SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE ur.user_id=$1::uuid AND p.name=$2)`, p.User.ID, permission).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return apperror.New(apperror.Forbidden, "", nil)
		}
	}
	if target != "" {
		return protectTarget(ctx, tx, target)
	}
	return nil
}
func protectTarget(ctx context.Context, tx pgx.Tx, id string) error {
	var protected bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid AND lower(r.name)='developer')`, id).Scan(&protected)
	if err != nil {
		return err
	}
	if protected {
		return apperror.New(apperror.Forbidden, "Developer accounts cannot be managed", nil)
	}
	return nil
}
func RequireAdmin(ctx context.Context, tx pgx.Tx) error {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles r ON r.id=ur.role_id WHERE u.active AND r.is_system AND lower(r.name)='admin'`).Scan(&n)
	if err != nil {
		return err
	}
	if n < 1 {
		return apperror.New(apperror.Conflict, "At least one active admin must remain", nil)
	}
	return nil
}
