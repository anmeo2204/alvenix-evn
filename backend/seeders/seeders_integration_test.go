package seeders

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/identity"
)

func fallbackHosts(cfg *pgxpool.Config) []string {
	var hosts []string
	for _, f := range cfg.ConnConfig.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	return hosts
}

// newSchemaPool mirrors the other integration helpers: only a local
// golang_core_test, in a random schema that is dropped afterwards.
func newSchemaPool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	connection := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	cfg, err := pgxpool.ParseConfig(connection)
	if err != nil {
		t.Fatal("invalid test database configuration (details hidden)")
	}
	local := func(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "::1" }
	if cfg.ConnConfig.Database != "golang_core_test" || !local(cfg.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test, never dev/production")
	}
	// Every primary and fallback host must be local before any connection.
	for _, h := range append([]string{cfg.ConnConfig.Host}, fallbackHosts(cfg)...) {
		if !local(h) && !strings.HasPrefix(h, "/") {
			t.Fatal("non-local test database host refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("test pool failed")
	}
	t.Cleanup(admin.Close)
	var db string
	if err = admin.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil || db != "golang_core_test" {
		t.Fatal("actual test database identity refused")
	}
	schema := pgx.Identifier{"seed_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("test schema creation failed")
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	scoped := cfg.Copy()
	scoped.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, scoped)
	if err != nil {
		t.Fatal("scoped test pool failed")
	}
	t.Cleanup(pool.Close)
	for _, path := range []string{"../migrations/20261109000100_identity.sql", "../migrations/20261117100100_rbac.sql"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("cannot read migration")
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		if _, err := pool.Exec(ctx, strings.Replace(up, "-- +goose Up", "", 1)); err != nil {
			t.Fatalf("migration Up failed: %v", err)
		}
	}
	return ctx, pool
}

type fixture struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
}

func newFixture(t *testing.T) fixture {
	ctx, pool := newSchemaPool(t)
	return fixture{t, ctx, pool}
}

func (f fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatalf("fixture exec failed: %v", err)
	}
}

func (f fixture) str(sql string, args ...any) string {
	f.t.Helper()
	var v string
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&v); err != nil {
		f.t.Fatalf("fixture query failed: %v", err)
	}
	return v
}

func (f fixture) roles(email string) string {
	return f.str(`SELECT coalesce(string_agg(r.name,',' ORDER BY r.name),'') FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN roles r ON r.id=ur.role_id WHERE u.email=$1`, email)
}

// snapshot is a stable text image of everything the seeders may touch.
func (f fixture) snapshot() string {
	return f.str(`SELECT coalesce((SELECT string_agg(email||'|'||password_hash||'|'||active::text||'|'||updated_at::text, ';' ORDER BY email) FROM users),'')
	  ||'#'||coalesce((SELECT string_agg(name||'|'||is_system::text||'|'||updated_at::text, ';' ORDER BY name) FROM roles),'')
	  ||'#'||coalesce((SELECT string_agg(user_id::text||'>'||role_id::text, ';' ORDER BY user_id, role_id) FROM user_roles),'')
	  ||'#'||(SELECT count(*) FROM role_permissions)::text`)
}

func (f fixture) hash(password string) string {
	h, err := identity.HashPassword(password)
	if err != nil {
		f.t.Fatal(err)
	}
	return h
}

func (f fixture) addUser(email string, active bool, password string) {
	f.exec(`INSERT INTO users (id,email,password_hash,active) VALUES (gen_random_uuid(),$1,$2,$3)`, email, f.hash(password), active)
}

func (f fixture) assign(email, role string) {
	f.exec(`INSERT INTO user_roles (user_id,role_id) SELECT u.id,r.id FROM users u, roles r WHERE u.email=$1 AND r.name=$2`, email, role)
}

func TestIntegrationFreshBootstrap(t *testing.T) {
	f := newFixture(t)
	t.Setenv(PasswordEnv, "first-test-only-password")
	if err := Database(f.ctx, f.pool); err != nil {
		t.Fatal(err)
	}
	hash := f.str(`SELECT password_hash FROM users WHERE email='admin@alvenix.vn'`)
	if ok, err := identity.VerifyPassword(hash, "first-test-only-password"); err != nil || !ok {
		t.Fatal("bootstrap hash does not verify")
	}
	if got := f.str(`SELECT string_agg(name||':'||is_system::text, ',' ORDER BY name COLLATE "C") FROM roles`); got != "Administrator:false,User:false,developer:true" {
		t.Fatalf("roles = %s", got)
	}
	if got := f.roles("admin@alvenix.vn"); got != "developer" {
		t.Fatalf("bootstrap account roles = %q", got)
	}
	if f.str(`SELECT count(*)::text FROM users`) != "1" || f.str(`SELECT count(*)::text FROM user_roles`) != "1" || f.str(`SELECT count(*)::text FROM role_permissions`) != "0" {
		t.Fatal("fresh bootstrap wrote more than the contract")
	}
}

func TestIntegrationRepeatedSeedingChangesNothing(t *testing.T) {
	f := newFixture(t)
	t.Setenv(PasswordEnv, "first-test-only-password")
	if err := Database(f.ctx, f.pool); err != nil {
		t.Fatal(err)
	}
	before := f.snapshot()
	t.Setenv(PasswordEnv, "second-test-only-password")
	for i := 0; i < 2; i++ {
		if err := Database(f.ctx, f.pool); err != nil {
			t.Fatal(err)
		}
	}
	if f.snapshot() != before {
		t.Fatal("repeated seeding changed data or reset the password")
	}
}

// Existing accounts keep password, active flag and every role assignment, and
// receive no role. The account roles below are what the fixture assigned.
func TestIntegrationExistingAccountsAreUntouched(t *testing.T) {
	for name, tc := range map[string]struct {
		active bool
		setup  func(f fixture)
		roles  string
	}{
		"custom role": {true, func(f fixture) {
			f.exec(`INSERT INTO roles (name,is_system) VALUES ('CustomRole',false)`)
			f.assign("admin@alvenix.vn", "CustomRole")
		}, "CustomRole"},
		"inactive": {false, func(f fixture) {
			f.exec(`INSERT INTO roles (name,is_system) VALUES ('CustomRole',false)`)
			f.assign("admin@alvenix.vn", "CustomRole")
		}, "CustomRole"},
		"no role": {true, func(f fixture) {}, ""},
		"developer account": {true, func(f fixture) {
			f.exec(`INSERT INTO roles (name,is_system) VALUES ('developer',true)`)
			f.assign("admin@alvenix.vn", "developer")
		}, "developer"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.addUser("admin@alvenix.vn", tc.active, "existing-test-only-password")
			f.addUser("other@example.com", true, "other-test-only-password")
			tc.setup(f)
			existing := f.str(`SELECT password_hash FROM users WHERE email='admin@alvenix.vn'`)
			t.Setenv(PasswordEnv, "seed-test-only-password-2")
			if err := Database(f.ctx, f.pool); err != nil {
				t.Fatal(err)
			}
			if f.str(`SELECT password_hash FROM users WHERE email='admin@alvenix.vn'`) != existing {
				t.Fatal("password hash changed")
			}
			if f.str(`SELECT active::text FROM users WHERE email='admin@alvenix.vn'`) != fmt.Sprint(tc.active) {
				t.Fatal("active status changed")
			}
			if got := f.roles("admin@alvenix.vn"); got != tc.roles {
				t.Fatalf("existing account roles = %q, want %q", got, tc.roles)
			}
			if f.roles("other@example.com") != "" || f.str(`SELECT count(*)::text FROM users`) != "2" {
				t.Fatal("another user changed")
			}
		})
	}
}

func TestIntegrationStandaloneRolesAssignNothing(t *testing.T) {
	f := newFixture(t)
	f.addUser("admin@alvenix.vn", true, "existing-test-only-password")
	f.exec(`INSERT INTO roles (name,is_system) VALUES ('CustomRole',false)`)
	f.assign("admin@alvenix.vn", "CustomRole")
	if err := Roles(f.ctx, f.pool); err != nil {
		t.Fatal(err)
	}
	if got := f.roles("admin@alvenix.vn"); got != "CustomRole" {
		t.Fatalf("standalone RoleSeeder changed assignments: %q", got)
	}
	if f.str(`SELECT count(*)::text FROM roles`) != "4" || f.str(`SELECT count(*)::text FROM user_roles`) != "1" {
		t.Fatal("standalone RoleSeeder wrote more than the three roles")
	}
	// An existing system developer role is accepted and stays as it is.
	before := f.snapshot()
	if err := Roles(f.ctx, f.pool); err != nil || f.snapshot() != before {
		t.Fatal("second RoleSeeder run changed data")
	}
}

// Roles that do not match the contract make the seeder fail without editing
// them, and the surrounding transaction rolls everything back.
func TestIntegrationConflictingRolesFailClosedAndRollBack(t *testing.T) {
	for name, setup := range map[string]string{
		"non-system developer":      `INSERT INTO roles (name,is_system) VALUES ('developer',false)`,
		"non-system Developer":      `INSERT INTO roles (name,is_system) VALUES ('Developer',false)`,
		"system Administrator":      `INSERT INTO roles (name,is_system) VALUES ('Administrator',true)`,
		"system user":               `INSERT INTO roles (name,is_system) VALUES ('user',true)`,
		"developer with permission": `WITH r AS (INSERT INTO roles (name,is_system) VALUES ('developer',true) RETURNING id), p AS (INSERT INTO permissions (name) VALUES ('x.y') RETURNING id) INSERT INTO role_permissions (role_id,permission_id) SELECT r.id,p.id FROM r,p`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.exec(setup)
			before := f.snapshot()
			t.Setenv(PasswordEnv, "seed-test-only-password-3")
			for _, run := range []func(context.Context, Execer) error{Database, Roles} {
				tx, err := f.pool.Begin(f.ctx)
				if err != nil {
					t.Fatal(err)
				}
				if err := run(f.ctx, tx); err == nil {
					t.Fatal("conflicting role accepted")
				}
				// A failed statement aborts the transaction, as main does.
				if err := tx.Rollback(f.ctx); err != nil {
					t.Fatal(err)
				}
				if f.snapshot() != before {
					t.Fatal("conflict left changes behind")
				}
			}
			// Checked before any insert, so even without a transaction nothing is written.
			if err := Database(f.ctx, f.pool); err == nil || f.snapshot() != before {
				t.Fatal("conflict wrote data outside a transaction")
			}
		})
	}
}

func TestIntegrationTransactionRollbackLeavesNothing(t *testing.T) {
	f := newFixture(t)
	before := f.snapshot()
	t.Setenv(PasswordEnv, "first-test-only-password")
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := Database(f.ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	if f.snapshot() != before {
		t.Fatal("rolled back seed left data")
	}
}

func TestIntegrationInvalidPasswordWritesNothing(t *testing.T) {
	f := newFixture(t)
	before := f.snapshot()
	for _, password := range []string{"", "short"} {
		t.Setenv(PasswordEnv, password)
		if err := Database(f.ctx, f.pool); err == nil {
			t.Fatal("seed accepted a missing or weak password")
		}
	}
	if f.snapshot() != before {
		t.Fatal("rows written despite failure")
	}
}
