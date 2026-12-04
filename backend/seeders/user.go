package seeders

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang-core/backend/internal/modules/identity"
)

// PasswordEnv names the explicit configuration for the bootstrap admin
// password. There is no default: the value never lives in source control.
const PasswordEnv = "SEED_ADMIN_PASSWORD"

const adminEmail = "admin@alvenix.vn"

// User inserts the bootstrap admin account when that email is absent. The
// password comes from SEED_ADMIN_PASSWORD and must satisfy the same policy and
// hashing as create-user; a missing or weak value fails before any write. An
// existing account is never changed, so re-running does not reset its password.
func User(ctx context.Context, db Execer) error {
	password := os.Getenv(PasswordEnv)
	if password == "" {
		return errors.New(PasswordEnv + " is required")
	}
	hash, err := identity.HashPassword(password)
	if err != nil {
		return fmt.Errorf("%s rejected by password policy: %w", PasswordEnv, err)
	}
	_, err = db.Exec(ctx,
		`INSERT INTO users (id, email, password_hash, active)
		 VALUES (gen_random_uuid(), $1, $2, true)
		 ON CONFLICT ON CONSTRAINT users_email_key DO NOTHING`,
		identity.NormalizeEmail(adminEmail), hash)
	return err
}
