// Package seeders is the data seed step, separate from Goose migrations.
// Goose matches php artisan migrate. This package matches php artisan db:seed:
// it is not recorded in goose_db_version and does not run during goose up.
package seeders

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Seeder names match Laravel class names. An empty class runs DatabaseSeeder.
const (
	DatabaseSeeder = "DatabaseSeeder"
	UserSeeder     = "UserSeeder"
	RoleSeeder     = "RoleSeeder"
)

// Execer is the subset of a pool or transaction the seeders write through.
type Execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// ByName returns the seeder function. An empty name is DatabaseSeeder.
func ByName(name string) (func(context.Context, Execer) error, error) {
	switch name {
	case "", DatabaseSeeder:
		return Database, nil
	case UserSeeder:
		return User, nil
	case RoleSeeder:
		return Roles, nil
	default:
		return nil, fmt.Errorf("unknown seeder %q", name)
	}
}

// Database validates the bootstrap password, creates the roles, then the admin
// account, which is the only place a role is assigned. Calling it again is
// safe: an existing email, role or assignment is left as it is.
func Database(ctx context.Context, db Execer) error {
	hash, err := adminHash()
	if err != nil {
		return fmt.Errorf("%s: %w", UserSeeder, err)
	}
	if err := Roles(ctx, db); err != nil {
		return fmt.Errorf("%s: %w", RoleSeeder, err)
	}
	if err := insertAdmin(ctx, db, hash); err != nil {
		return fmt.Errorf("%s: %w", UserSeeder, err)
	}
	return nil
}
