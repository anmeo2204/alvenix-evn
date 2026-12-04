package seeders

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/rbac"
)

// roleConflict makes Roles fail when an existing role with a seeded name does
// not match the contract: developer must be a system role without permission
// rows (it already receives every permission), Administrator and User must not
// be system roles. The check runs before any insert and never changes the
// existing row. rbac.RoleDeveloper is a code constant, so it is safe to inline
// into the DO block, which cannot take parameters.
var roleConflict = fmt.Sprintf(`DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM roles r
    WHERE (lower(r.name) = lower('%s')
           AND (NOT r.is_system
                OR EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id)))
       OR (lower(r.name) IN ('administrator', 'user') AND r.is_system)
  ) THEN
    RAISE EXCEPTION 'seeded role name conflicts with an existing role';
  END IF;
END $$`, rbac.RoleDeveloper)

// Roles inserts developer, Administrator and User when those names are absent.
// developer is a system role with no permission rows. It never edits an
// existing role and never assigns a role to a user: the first developer grant
// belongs to User, only for the account it creates.
func Roles(ctx context.Context, db Execer) error {
	if _, err := db.Exec(ctx, roleConflict); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "P0001" {
			return errors.New("existing role conflicts with the seeded role contract")
		}
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO roles (name, description, is_system) VALUES
		    ($1, 'Full access without a permission mapping', true),
		    ('Administrator', 'Seeded role', false),
		    ('User', 'Seeded role', false)
		 ON CONFLICT ((lower(name))) DO NOTHING`,
		rbac.RoleDeveloper)
	return err
}
