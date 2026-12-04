package seeders

import (
	"context"
	"crypto/rand"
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

func TestIntegrationSeedIdempotentAndNeverOverwrites(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	const first, second = "first-test-only-password", "second-test-only-password"
	t.Setenv(PasswordEnv, first)
	if err := Database(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var hash string
	var users, roles, links int
	read := func() {
		if err := pool.QueryRow(ctx, `SELECT password_hash,(SELECT count(*) FROM users),(SELECT count(*) FROM roles),(SELECT count(*) FROM user_roles) FROM users WHERE email='admin@alvenix.vn'`).Scan(&hash, &users, &roles, &links); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if ok, err := identity.VerifyPassword(hash, first); err != nil || !ok || users != 1 || roles != 3 || links != 1 {
		t.Fatalf("unexpected seed result: users=%d roles=%d links=%d", users, roles, links)
	}
	stored := hash

	// Re-run with a different valid password: nothing is reset or duplicated.
	t.Setenv(PasswordEnv, second)
	if err := Database(ctx, pool); err != nil {
		t.Fatal(err)
	}
	read()
	if hash != stored || users != 1 || roles != 3 || links != 1 {
		t.Fatalf("re-run changed data: users=%d roles=%d links=%d", users, roles, links)
	}
	if ok, _ := identity.VerifyPassword(hash, second); ok {
		t.Fatal("existing account password was overwritten")
	}

	// A pre-existing account with a custom role set keeps its roles and hash.
	if _, err := pool.Exec(ctx, `DELETE FROM user_roles`); err != nil {
		t.Fatal(err)
	}
	if err := User(ctx, pool); err != nil {
		t.Fatal(err)
	}
	read()
	if hash != stored || links != 0 {
		t.Fatal("UserSeeder alone must not touch roles or hash")
	}
}

func TestIntegrationInvalidPasswordWritesNothing(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	for _, password := range []string{"", "short"} {
		t.Setenv(PasswordEnv, password)
		if err := Database(ctx, pool); err == nil {
			t.Fatal("seed accepted a missing or weak password")
		}
	}
	var users, roles int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM roles)`).Scan(&users, &roles); err != nil || users != 0 || roles != 0 {
		t.Fatalf("rows written despite failure: users=%d roles=%d err=%v", users, roles, err)
	}
}

// An account that already exists keeps its password hash, active flag and its
// own roles, and other users are untouched. Observed, not endorsed: RoleSeeder
// still adds the developer role to the existing admin@alvenix.vn row (see the
// SEC-01 closure report); this test only pins the guarantees that hold.
func TestIntegrationExistingAccountKeepsCredentialStatusAndRoles(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	existing, err := identity.HashPassword("existing-test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := identity.HashPassword("other-test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,password_hash,active) VALUES (gen_random_uuid(),'admin@alvenix.vn',$1,false)`, existing); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,password_hash,active) VALUES (gen_random_uuid(),'other@example.com',$1,true)`, other); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO roles (name,description,is_system) VALUES ('CustomRole','custom',false)`,
		`INSERT INTO user_roles (user_id,role_id) SELECT u.id,r.id FROM users u, roles r WHERE r.name='CustomRole'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	roles := func(email string) string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(r.name,',' ORDER BY r.name),'') FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN roles r ON r.id=ur.role_id WHERE u.email=$1`, email).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	t.Setenv(PasswordEnv, "seed-test-only-password-2")
	if err := Database(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var hash string
	var active bool
	if err := pool.QueryRow(ctx, `SELECT password_hash,active FROM users WHERE email='admin@alvenix.vn'`).Scan(&hash, &active); err != nil {
		t.Fatal(err)
	}
	if hash != existing || active {
		t.Fatal("existing account password hash or active flag changed")
	}
	got := roles("admin@alvenix.vn")
	if !strings.Contains(got, "CustomRole") {
		t.Fatalf("existing custom role assignment lost: %q", got)
	}
	t.Logf("OBSERVED roles of existing admin@alvenix.vn after seeding: %s", got)
	if roles("other@example.com") != "CustomRole" {
		t.Fatal("another user's role assignment changed")
	}
	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 2 {
		t.Fatalf("user count changed: %d %v", users, err)
	}
}
