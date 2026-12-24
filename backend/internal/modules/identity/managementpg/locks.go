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

// writerLockKey is the pg_advisory_xact_lock key shared by all management writers.
const writerLockKey int64 = 0x676f6c616e67 // "golang"

// Lock serializes management writers, locks distinct actor/target users in UUID
// order and revalidates authority after all waits. Ordinary logout linearizes
// against the session check here. Bootstrap/seed require quiesced writers.
func Lock(ctx context.Context, tx pgx.Tx, target string, permissions ...string) error {
	// One transaction-scoped advisory lock serializes every management writer;
	// it needs no seeded row, so a database holding only developer works.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, writerLockKey); err != nil {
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
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id=$1::uuid FOR UPDATE`, id).Scan(&locked)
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
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s JOIN users u ON u.id=s.user_id WHERE u.id=$1::uuid AND u.active AND s.token_hash=$2 AND s.expires_at>clock_timestamp())`, p.User.ID, p.SessionHash[:]).Scan(&valid)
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
		if err := protectTarget(ctx, tx, target); err != nil {
			return err
		}
		return requireTargetInScope(ctx, tx, p.User.ID, target)
	}
	return nil
}

// requireTargetInScope stops a non-developer from managing a user who holds a
// permission the actor lacks (no takeover of a more privileged account).
func requireTargetInScope(ctx context.Context, tx pgx.Tx, actor, target string) error {
	var outranks bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid AND lower(r.name)='developer')
		AND EXISTS(SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=$2::uuid
			AND rp.permission_id NOT IN (SELECT rp2.permission_id FROM user_roles ur2 JOIN role_permissions rp2 ON rp2.role_id=ur2.role_id WHERE ur2.user_id=$1::uuid))`, actor, target).Scan(&outranks)
	if err != nil {
		return err
	}
	if outranks {
		return apperror.New(apperror.Forbidden, "You cannot manage a user with permissions you do not hold", nil)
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
