package seeders

import (
	"context"

	"golang-core/backend/internal/modules/identity"
)

// Local login created by UserSeeder. The password stays in this file, the
// same way a Laravel UserSeeder keeps a local password. create-user still
// refuses passwords shorter than 15 characters; login accepts this hash.
const (
	adminEmail    = "admin@alvenix.vn"
	adminPassword = "L1nht1nh"
)

// User inserts the local admin account when that email is absent.
func User(ctx context.Context, db Execer) error {
	hash, err := identity.HashSeedPassword(adminPassword)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx,
		`INSERT INTO users (id, email, password_hash, active)
		 VALUES (gen_random_uuid(), $1, $2, true)
		 ON CONFLICT ON CONSTRAINT users_email_key DO NOTHING`,
		identity.NormalizeEmail(adminEmail), hash)
	return err
}
