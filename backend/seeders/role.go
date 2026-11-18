package seeders

import (
	"context"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
)

// Roles inserts developer, Administrator and User when those names are absent.
// developer is a system role with no permission rows. The seeded user, when
// present, receives developer. Administrator and User stay unassigned.
func Roles(ctx context.Context, db Execer) error {
	if _, err := db.Exec(ctx,
		`INSERT INTO roles (name, description, is_system) VALUES
		    ($1, 'Full access without a permission mapping', true),
		    ('Administrator', 'Seeded role', false),
		    ('User', 'Seeded role', false)
		 ON CONFLICT ((lower(name))) DO NOTHING`,
		rbac.RoleDeveloper); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`UPDATE roles SET is_system = true
		 WHERE lower(name) = lower($1) AND NOT is_system`,
		rbac.RoleDeveloper); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id)
		 SELECT u.id, r.id
		 FROM users u
		 JOIN roles r ON lower(r.name) = lower($2)
		 WHERE u.email = $1
		 ON CONFLICT DO NOTHING`,
		identity.NormalizeEmail(adminEmail), rbac.RoleDeveloper)
	return err
}
