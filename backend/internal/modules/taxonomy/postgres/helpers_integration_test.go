package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/taxonomy"
)

const (
	identityMigration = "../../../../migrations/20261109000100_identity.sql"
	contentMigration  = "../../../../migrations/20261114000100_content.sql"
	softDeleteMigr    = "../../../../migrations/20261117000100_content_soft_delete.sql"
	rbacMigration     = "../../../../migrations/20261117100100_rbac.sql"
	taxonomyMigration = "../../../../migrations/20261118000100_taxonomy.sql"
	sortOrderMigr     = "../../../../migrations/20261126000100_category_sort_order.sql"
)

var taxonomyTables = []string{"categories", "tags", "content_categories", "content_tags"}

// newSchemaPool is opt-in only: it needs a dedicated local golang_core_test
// database and works in a disposable random schema that it drops afterwards.
// It never touches public and never creates or drops a database. The Down this
// package runs (the taxonomy migration's) happens only inside that random
// schema. The returned pool has search_path set to that schema; no migration is
// applied yet.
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
	local := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	if cfg.ConnConfig.Database != "golang_core_test" || !local(cfg.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test, never dev/production")
	}
	for _, f := range cfg.ConnConfig.Fallbacks {
		if !local(f.Host) {
			t.Fatal("non-local fallback refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	t.Cleanup(cancel)
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("test pool failed")
	}
	t.Cleanup(admin.Close)
	if err = admin.Ping(ctx); err != nil {
		t.Fatal("test database connection failed (details hidden)")
	}
	schema := pgx.Identifier{"taxonomy_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("test schema creation failed")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	scoped := cfg.Copy()
	scoped.ConnConfig.RuntimeParams["search_path"] = schema
	scoped.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, scoped)
	if err != nil {
		t.Fatal("scoped test pool failed")
	}
	t.Cleanup(pool.Close)
	return ctx, pool
}

// migrationSQL returns the Goose Up or Down section of one migration file.
func migrationSQL(t *testing.T, path, section string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read migration")
	}
	up, down, found := strings.Cut(string(raw), "-- +goose Down")
	if !found {
		t.Fatal("missing Down annotation")
	}
	if section == "up" {
		return strings.Replace(up, "-- +goose Up", "", 1)
	}
	return down
}

// newBase applies the migrations that precede taxonomy: identity, content,
// content soft delete and RBAC.
func newBase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{identityMigration, contentMigration, softDeleteMigr, rbacMigration} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatalf("migration Up failed for %s: %v", path, err)
		}
	}
	return ctx, pool
}

// newRepo applies every migration including taxonomy.
func newRepo(t *testing.T) (context.Context, *pgxpool.Pool, *Repository) {
	t.Helper()
	ctx, pool := newBase(t)
	if _, err := pool.Exec(ctx, migrationSQL(t, taxonomyMigration, "up")); err != nil {
		t.Fatalf("taxonomy migration Up failed: %v", err)
	}
	if _, err := pool.Exec(ctx, migrationSQL(t, sortOrderMigr, "up")); err != nil {
		t.Fatalf("sort_order migration Up failed: %v", err)
	}
	return ctx, pool, New(pool)
}

func exec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(ctx, sql, args...).Scan(&out); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return out
}

func queryInt(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(ctx, sql, args...).Scan(&out); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return out
}

func tableExists(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
		t.Fatal("table lookup failed")
	}
	return exists
}

// baseTables lists the tables of the test schema, sorted.
func baseTables(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name COLLATE "C"`)
	if err != nil {
		t.Fatalf("table list failed: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal("table scan failed")
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("table list failed")
	}
	return out
}

// tableText is the text of every row of a table, so two values are equal only
// when no row (timestamps included) changed.
func tableText(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) string {
	t.Helper()
	return queryString(t, ctx, pool, `SELECT COALESCE(string_agg(x::text, '|' ORDER BY x::text), '') FROM `+pgx.Identifier{table}.Sanitize()+` x`)
}

func insertContent(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) string {
	t.Helper()
	return queryString(t, ctx, pool, `INSERT INTO contents (title, slug) VALUES ($1, $1) RETURNING id::text`, slug)
}

func softDeleteContent(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) {
	t.Helper()
	exec(t, ctx, pool, `UPDATE contents SET deleted_at = now() WHERE id = $1::uuid`, id)
}

func insertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) string {
	t.Helper()
	return queryString(t, ctx, pool, `INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), $1, 'not-a-real-hash') RETURNING id::text`, email)
}

func mustCategory(t *testing.T, repo *Repository, name, slug string, parent *string) taxonomy.Category {
	t.Helper()
	c, err := repo.CreateCategory(t.Context(), taxonomy.Category{Name: name, Slug: slug, ParentID: parent})
	if err != nil {
		t.Fatalf("create category %q: %v", slug, err)
	}
	return c
}

func mustTag(t *testing.T, repo *Repository, name, slug string) taxonomy.Tag {
	t.Helper()
	tag, err := repo.CreateTag(t.Context(), taxonomy.Tag{Name: name, Slug: slug})
	if err != nil {
		t.Fatalf("create tag %q: %v", slug, err)
	}
	return tag
}

func str(s string) *string { return &s }

// requirePgError checks the SQLSTATE and constraint name of a database error.
func requirePgError(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) {
		t.Fatalf("want PostgreSQL error %s on %s, got %v", code, constraint, err)
	}
	if pgerr.Code != code || pgerr.ConstraintName != constraint {
		t.Fatalf("PostgreSQL error = %s on %q, want %s on %q", pgerr.Code, pgerr.ConstraintName, code, constraint)
	}
}

// runTogether starts every fn on its own goroutine after all of them are ready
// and returns their errors in order.
func runTogether(fns ...func() error) []error {
	errs := make([]error, len(fns))
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	for i, fn := range fns {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			errs[i] = fn()
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return errs
}

// warmPool opens n connections up front so the concurrent calls of a test do
// not start staggered by connection setup.
func warmPool(t *testing.T, ctx context.Context, pool *pgxpool.Pool, n int) {
	t.Helper()
	conns := make([]*pgxpool.Conn, 0, n)
	for range n {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal("cannot warm the pool")
		}
		conns = append(conns, conn)
	}
	for _, conn := range conns {
		conn.Release()
	}
}
