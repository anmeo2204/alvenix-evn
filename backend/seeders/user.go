package seeders

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
)

// PasswordEnv names the explicit configuration for the bootstrap admin
// password. There is no default: the value never lives in source control.
const PasswordEnv = "SEED_ADMIN_PASSWORD"

const adminEmail = "admin@alvenix.vn"

// adminHash validates SEED_ADMIN_PASSWORD with the Identity policy and hashes it.
func adminHash() (string, error) {
	password := os.Getenv(PasswordEnv)
	if password == "" {
		return "", errors.New(PasswordEnv + " is required")
	}
	hash, err := identity.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("%s rejected by password policy: %w", PasswordEnv, err)
	}
	return hash, nil
}

// User inserts the bootstrap admin account when that email is absent. The
// password comes from SEED_ADMIN_PASSWORD and must satisfy the same policy and
// hashing as create-user; a missing or weak value fails before any write. An
// existing account is never changed: no password reset, no status change and no
// role change. Only an account created by this statement receives the system
// developer role, if that role already exists.
func User(ctx context.Context, db Execer) error {
	hash, err := adminHash()
	if err != nil {
		return err
	}
	return insertAdmin(ctx, db, hash)
}

func insertAdmin(ctx context.Context, db Execer, hash string) error {
	_, err := db.Exec(ctx,
		`WITH created AS (
		     INSERT INTO users (id, email, password_hash, active)
		     VALUES (gen_random_uuid(), $1, $2, true)
		     ON CONFLICT ON CONSTRAINT users_email_key DO NOTHING
		     RETURNING id)
		 INSERT INTO user_roles (user_id, role_id)
		 SELECT c.id, r.id FROM created c
		 JOIN roles r ON lower(r.name) = lower($3) AND r.is_system`,
		identity.NormalizeEmail(adminEmail), hash, rbac.RoleDeveloper)
	return err
}
