package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/rbac"
)

const (
	identityMigration = "../../../../migrations/20261109000100_identity.sql"
	contentMigration  = "../../../../migrations/20261114000100_content.sql"
	softDeleteMigr    = "../../../../migrations/20261117000100_content_soft_delete.sql"
	rbacMigration     = "../../../../migrations/20261117100100_rbac.sql"
)

var rbacTables = []string{"roles", "permissions", "user_roles", "role_permissions"}

// newSchemaPool is opt-in only: it needs a dedicated local golang_core_test
// database and works in a disposable random schema that it drops afterwards.
// It never touches public. The one Down this package runs is the RBAC
// migration's, inside that random schema (decision D8). The returned pool has
// search_path set to that schema; no migration is applied yet.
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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

	var actualDB, server, client, account, sessionAccount string
	var actualPort int
	var canCreate, recovery, readOnly bool
	if err = admin.QueryRow(ctx, `SELECT current_database(),host(inet_server_addr()),host(inet_client_addr()),inet_server_port(),current_user,session_user,has_database_privilege(current_user,current_database(),'CREATE'),pg_is_in_recovery(),current_setting('transaction_read_only')='on'`).Scan(&actualDB, &server, &client, &actualPort, &account, &sessionAccount, &canCreate, &recovery, &readOnly); err != nil {
		t.Fatal("cannot verify actual test connection (details hidden)")
	}
	if actualDB != "golang_core_test" || !local(server) || !local(client) || actualPort != int(cfg.ConnConfig.Port) || account != cfg.ConnConfig.User || sessionAccount != account || !canCreate || recovery || readOnly {
		t.Fatal("actual test connection identity or schema rights refused")
	}
	schema := pgx.Identifier{"rbac_test_" + strings.ToLower(rand.Text())}.Sanitize()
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

// newDB applies the identity, content and RBAC Up migrations.
func newDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{identityMigration, contentMigration, softDeleteMigr, rbacMigration, "../../../../migrations/20261125000100_auth_generation.sql"} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatalf("migration Up failed for %s: %v", path, err)
		}
	}
	return ctx, pool
}

func exec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return s
}

func count(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func requireCounts(t *testing.T, ctx context.Context, pool *pgxpool.Pool, want map[string]int) {
	t.Helper()
	for table, n := range want {
		if got := count(t, ctx, pool, table); got != n {
			t.Errorf("%s has %d rows, want %d", table, got, n)
		}
	}
}

func insertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string, active bool) string {
	t.Helper()
	return queryString(t, ctx, pool, `INSERT INTO users (id, email, password_hash, active) VALUES (gen_random_uuid(), $1, 'not-a-real-hash', $2) RETURNING id::text`, email, active)
}

func insertRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string, isSystem bool) string {
	t.Helper()
	return queryString(t, ctx, pool, `INSERT INTO roles (name, description, is_system) VALUES ($1, 'custom description', $2) RETURNING id::text`, name, isSystem)
}

func insertPermission(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) string {
	t.Helper()
	return queryString(t, ctx, pool, `INSERT INTO permissions (name, description) VALUES ($1, 'custom permission') RETURNING id::text`, name)
}

// snapshot returns the text of every row of the four RBAC tables, so two
// snapshots are equal only when no row (including timestamps) changed.
func snapshot(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range rbacTables {
		out[table] = queryString(t, ctx, pool, `SELECT COALESCE(string_agg(x::text, E'\n' ORDER BY x::text), '') FROM `+table+` x`)
	}
	return out
}

func requireSnapshot(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, table := range rbacTables {
		if got[table] != want[table] {
			t.Errorf("%s changed:\n got %q\nwant %q", table, got[table], want[table])
		}
	}
}

// rolePermissions maps lower(role name) to its sorted permission names.
func rolePermissions(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string][]string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT lower(r.name), p.name FROM role_permissions rp JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id`)
	if err != nil {
		t.Fatalf("role permission query: %v", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var role, perm string
		if err := rows.Scan(&role, &perm); err != nil {
			t.Fatal(err)
		}
		out[role] = append(out[role], perm)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, perms := range out {
		slices.Sort(perms)
	}
	return out
}

func requireMatrix(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	got := rolePermissions(t, ctx, pool)
	if len(got) != 3 {
		t.Fatalf("roles with permissions: %v", got)
	}
	for _, role := range rbac.SystemRoles() {
		var want []string
		for _, p := range role.Permissions {
			want = append(want, string(p))
		}
		slices.Sort(want)
		if !slices.Equal(got[role.Name], want) {
			t.Errorf("%s permissions = %v, want %v", role.Name, got[role.Name], want)
		}
	}
}

func tableExists(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
		t.Fatal("table lookup failed")
	}
	return exists
}

func collect(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		t.Fatalf("introspection query failed: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// TestIntegrationSchemaStructure introspects pg_catalog for columns, types,
// nullability, defaults, constraints and indexes of the four tables.
func TestIntegrationSchemaStructure(t *testing.T) {
	ctx, pool := newDB(t)

	columns := map[string][]string{
		"roles": {
			"id|uuid|true|gen_random_uuid()",
			"name|character varying(100)|true|",
			"description|text|false|",
			"is_system|boolean|true|false",
			"created_at|timestamp with time zone|true|now()",
			"updated_at|timestamp with time zone|true|now()",
		},
		"permissions": {
			"id|uuid|true|gen_random_uuid()",
			"name|character varying(150)|true|",
			"description|text|false|",
			"created_at|timestamp with time zone|true|now()",
		},
		"user_roles":       {"user_id|uuid|true|", "role_id|uuid|true|"},
		"role_permissions": {"role_id|uuid|true|", "permission_id|uuid|true|"},
	}
	// name|type|primary|unique-etc.: conname|contype|confdeltype|columns|referenced table|referenced columns
	constraints := map[string][]string{
		"roles":       {"roles_pkey|p|-|id||"},
		"permissions": {"permissions_pkey|p|-|id||", "permissions_name_key|u|-|name||"},
		"user_roles": {
			"user_roles_pkey|p|-|user_id,role_id||",
			"user_roles_user_id_fkey|f|c|user_id|users|id",
			"user_roles_role_id_fkey|f|c|role_id|roles|id",
		},
		"role_permissions": {
			"role_permissions_pkey|p|-|role_id,permission_id||",
			"role_permissions_role_id_fkey|f|c|role_id|roles|id",
			"role_permissions_permission_id_fkey|f|c|permission_id|permissions|id",
		},
	}
	// index name|unique|primary|key columns
	indexes := map[string][]string{
		"roles":       {"roles_pkey|true|true|id", "roles_name_lower_key|true|false|lower(name)"},
		"permissions": {"permissions_pkey|true|true|id", "permissions_name_key|true|false|name"},
		"user_roles": {
			"user_roles_pkey|true|true|user_id,role_id",
			"user_roles_role_id_idx|false|false|role_id",
		},
		"role_permissions": {
			"role_permissions_pkey|true|true|role_id,permission_id",
			"role_permissions_permission_id_idx|false|false|permission_id",
		},
	}

	for _, table := range rbacTables {
		t.Run(table, func(t *testing.T) {
			gotColumns := collect(t, ctx, pool, `
				SELECT a.attname || '|' || format_type(a.atttypid, a.atttypmod) || '|' || a.attnotnull::text || '|' || COALESCE(pg_get_expr(d.adbin, d.adrelid), '')
				FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
				WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped`, table)
			wantColumns := slices.Clone(columns[table])
			slices.Sort(wantColumns)
			if !slices.Equal(gotColumns, wantColumns) {
				t.Errorf("columns:\n got %q\nwant %q", gotColumns, wantColumns)
			}

			gotConstraints := collect(t, ctx, pool, `
				SELECT concat_ws('|', c.conname::text, c.contype::text,
					CASE WHEN c.contype = 'f' THEN c.confdeltype::text ELSE '-' END,
					(SELECT string_agg(a.attname::text, ',' ORDER BY k.ord) FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum),
					COALESCE(ref.relname::text, ''),
					COALESCE((SELECT string_agg(a.attname::text, ',' ORDER BY k.ord) FROM unnest(c.confkey) WITH ORDINALITY AS k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum), ''))
				FROM pg_constraint c LEFT JOIN pg_class ref ON ref.oid = c.confrelid
				WHERE c.conrelid = to_regclass($1) AND c.contype IN ('p', 'u', 'f', 'c')`, table)
			wantConstraints := slices.Clone(constraints[table])
			slices.Sort(wantConstraints)
			if !slices.Equal(gotConstraints, wantConstraints) {
				t.Errorf("constraints:\n got %q\nwant %q", gotConstraints, wantConstraints)
			}

			gotIndexes := collect(t, ctx, pool, `
				SELECT concat_ws('|', ic.relname::text, i.indisunique::text, i.indisprimary::text,
					(SELECT string_agg(pg_get_indexdef(i.indexrelid, n, true), ',' ORDER BY n) FROM generate_series(1, i.indnkeyatts::int) AS n))
				FROM pg_index i JOIN pg_class ic ON ic.oid = i.indexrelid
				WHERE i.indrelid = to_regclass($1)`, table)
			keys := map[string]string{}
			for i, def := range gotIndexes {
				if strings.HasPrefix(def, "roles_name_lower_key|") {
					// The expression text differs slightly between PostgreSQL versions.
					if !strings.HasPrefix(def, "roles_name_lower_key|true|false|lower(") || !strings.Contains(def, "name") {
						t.Errorf("roles_name_lower_key = %q, want a unique index on lower(name)", def)
					}
					gotIndexes[i] = "roles_name_lower_key|true|false|lower(name)"
					def = gotIndexes[i]
				}
				_, key, _ := strings.Cut(strings.SplitN(def, "|", 3)[2], "|")
				if other, dup := keys[key]; dup {
					t.Errorf("duplicate indexes on %q: %s and %s", key, other, def)
				}
				keys[key] = def
			}
			slices.Sort(gotIndexes)
			wantIndexes := slices.Clone(indexes[table])
			slices.Sort(wantIndexes)
			if !slices.Equal(gotIndexes, wantIndexes) {
				t.Errorf("indexes:\n got %q\nwant %q", gotIndexes, wantIndexes)
			}
		})
	}

	// pg_get_indexdef on the whole definition names a unique index on lower(name).
	def := queryString(t, ctx, pool, `SELECT pg_get_indexdef(to_regclass('roles_name_lower_key'))`)
	if !strings.HasPrefix(def, "CREATE UNIQUE INDEX roles_name_lower_key ON ") || !strings.Contains(def, "lower(") {
		t.Errorf("roles_name_lower_key definition: %s", def)
	}
	// Every foreign key of the junction tables is ON DELETE CASCADE.
	if n := queryString(t, ctx, pool, `SELECT count(*)::text FROM pg_constraint WHERE contype = 'f' AND confdeltype = 'c' AND conrelid IN (to_regclass('user_roles'), to_regclass('role_permissions'))`); n != "4" {
		t.Errorf("cascading junction foreign keys = %s, want 4", n)
	}
	// The migration seeds nothing.
	requireCounts(t, ctx, pool, map[string]int{"roles": 0, "permissions": 0, "user_roles": 0, "role_permissions": 0})
}

func TestIntegrationDefaultsAndUniqueNames(t *testing.T) {
	ctx, pool := newDB(t)
	var roleID, permID string
	var isSystem bool
	if err := pool.QueryRow(ctx, `INSERT INTO roles (name) VALUES ('admin') RETURNING id::text, is_system`).Scan(&roleID, &isSystem); err != nil || len(roleID) != 36 || isSystem {
		t.Fatalf("role defaults: %q %v %v", roleID, isSystem, err)
	}
	if permID = insertPermission(t, ctx, pool, "content.read"); len(permID) != 36 {
		t.Fatalf("permission id %q", permID)
	}

	for name, tc := range map[string]struct{ sql, constraint string }{
		"role name differing by case":  {`INSERT INTO roles (name) VALUES ('Admin')`, "roles_name_lower_key"},
		"role name upper case":         {`INSERT INTO roles (name) VALUES ('ADMIN')`, "roles_name_lower_key"},
		"duplicate permission name":    {`INSERT INTO permissions (name) VALUES ('content.read')`, "permissions_name_key"},
		"role name over 100 chars":     {`INSERT INTO roles (name) VALUES (repeat('x', 101))`, ""},
		"permission name over 150":     {`INSERT INTO permissions (name) VALUES (repeat('x', 151))`, ""},
		"user role for unknown user":   {`INSERT INTO user_roles (user_id, role_id) SELECT gen_random_uuid(), id FROM roles`, ""},
		"role permission unknown role": {`INSERT INTO role_permissions (role_id, permission_id) SELECT gen_random_uuid(), id FROM permissions`, ""},
	} {
		_, err := pool.Exec(ctx, tc.sql)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Errorf("%s: %v", name, err)
		} else if tc.constraint != "" && (pgErr.Code != "23505" || pgErr.ConstraintName != tc.constraint) {
			t.Errorf("%s: code %s constraint %s, want 23505 %s", name, pgErr.Code, pgErr.ConstraintName, tc.constraint)
		}
	}
	requireCounts(t, ctx, pool, map[string]int{"roles": 1, "permissions": 1})
}

func TestIntegrationForeignKeyCascade(t *testing.T) {
	for name, tc := range map[string]struct {
		sql  string
		want map[string]int
	}{
		"delete user removes only its user_roles": {
			`DELETE FROM users WHERE email = 'u1@example.com'`,
			map[string]int{"users": 1, "roles": 2, "permissions": 2, "user_roles": 1, "role_permissions": 3},
		},
		"delete role removes its user_roles and role_permissions": {
			`DELETE FROM roles WHERE name = 'r1'`,
			map[string]int{"users": 2, "roles": 1, "permissions": 2, "user_roles": 1, "role_permissions": 1},
		},
		"delete permission removes its role_permissions": {
			`DELETE FROM permissions WHERE name = 'p1'`,
			map[string]int{"users": 2, "roles": 2, "permissions": 1, "user_roles": 3, "role_permissions": 1},
		},
		"deleting junction rows keeps the parents": {
			`WITH a AS (DELETE FROM user_roles), b AS (DELETE FROM role_permissions) SELECT 1`,
			map[string]int{"users": 2, "roles": 2, "permissions": 2, "user_roles": 0, "role_permissions": 0},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, pool := newDB(t)
			u1 := insertUser(t, ctx, pool, "u1@example.com", true)
			u2 := insertUser(t, ctx, pool, "u2@example.com", true)
			r1 := insertRole(t, ctx, pool, "r1", false)
			r2 := insertRole(t, ctx, pool, "r2", false)
			p1 := insertPermission(t, ctx, pool, "p1")
			p2 := insertPermission(t, ctx, pool, "p2")
			for _, ur := range [][2]string{{u1, r1}, {u1, r2}, {u2, r1}} {
				exec(t, ctx, pool, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, ur[0], ur[1])
			}
			for _, rp := range [][2]string{{r1, p1}, {r1, p2}, {r2, p1}} {
				exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2)`, rp[0], rp[1])
			}
			exec(t, ctx, pool, tc.sql)
			requireCounts(t, ctx, pool, tc.want)
		})
	}
}

// TestIntegrationMigrationUpDownUp runs the RBAC Down only inside this
// test's random schema in golang_core_test (decision D8).
func TestIntegrationMigrationUpDownUp(t *testing.T) {
	ctx, pool := newDB(t)
	for _, table := range rbacTables {
		if !tableExists(t, ctx, pool, table) {
			t.Fatalf("%s missing after Up", table)
		}
	}
	userID := insertUser(t, ctx, pool, "keep@example.com", true)

	exec(t, ctx, pool, migrationSQL(t, rbacMigration, "down"))
	for _, table := range rbacTables {
		if tableExists(t, ctx, pool, table) {
			t.Errorf("%s survived Down", table)
		}
	}
	if !tableExists(t, ctx, pool, "users") || !tableExists(t, ctx, pool, "contents") {
		t.Fatal("Down removed tables of other modules")
	}
	if got := queryString(t, ctx, pool, `SELECT id::text FROM users`); got != userID {
		t.Fatal("Down changed users")
	}

	exec(t, ctx, pool, migrationSQL(t, rbacMigration, "up"))
	for _, table := range rbacTables {
		if !tableExists(t, ctx, pool, table) {
			t.Errorf("%s missing after second Up", table)
		}
	}
	requireCounts(t, ctx, pool, map[string]int{"roles": 0, "permissions": 0, "user_roles": 0, "role_permissions": 0})
	// The recreated schema is usable.
	if err := rbac.NewService(New(pool)).Sync(ctx); err != nil {
		t.Fatalf("Sync after Down and Up: %v", err)
	}
}

func TestIntegrationSyncCreatesCatalogAndRolesWithoutAssigningUsers(t *testing.T) {
	ctx, pool := newDB(t)
	insertUser(t, ctx, pool, "one@example.com", true)
	insertUser(t, ctx, pool, "two@example.com", true)
	insertUser(t, ctx, pool, "off@example.com", false)
	service := rbac.NewService(New(pool))

	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	requireCounts(t, ctx, pool, map[string]int{"permissions": 23, "roles": 3, "role_permissions": 23 + 11 + 4, "user_roles": 0, "users": 3})
	requireMatrix(t, ctx, pool)
	if n := queryString(t, ctx, pool, `SELECT count(*)::text FROM roles WHERE is_system AND name IN ('admin', 'editor', 'viewer')`); n != "3" {
		t.Fatalf("system roles = %s, want 3", n)
	}
	names := collect(t, ctx, pool, `SELECT name FROM permissions`)
	var want []string
	for _, def := range rbac.Catalog() {
		want = append(want, string(def.Name))
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("permissions = %v, want %v", names, want)
	}

	first := snapshot(t, ctx, pool)
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), first)
	requireCounts(t, ctx, pool, map[string]int{"permissions": 23, "roles": 3, "role_permissions": 38, "user_roles": 0})
}

func TestIntegrationSyncLeavesCustomDataAlone(t *testing.T) {
	ctx, pool := newDB(t)
	service := rbac.NewService(New(pool))
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	support := insertRole(t, ctx, pool, "Support", false)
	reports := insertPermission(t, ctx, pool, "reports.view")
	read := queryString(t, ctx, pool, `SELECT id::text FROM permissions WHERE name = 'content.read'`)
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2), ($1, $3)`, support, reports, read)
	// A non-catalog permission wrongly mapped to a system role is unmapped, but
	// the permission row itself stays (D4).
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) SELECT id, $1::uuid FROM roles WHERE name = 'admin'`, reports)
	before := map[string]string{
		"support role":     queryString(t, ctx, pool, `SELECT r::text FROM roles r WHERE id = $1`, support),
		"support mappings": queryString(t, ctx, pool, `SELECT string_agg(rp::text, ',' ORDER BY rp::text) FROM role_permissions rp WHERE role_id = $1`, support),
		"custom perm":      queryString(t, ctx, pool, `SELECT p::text FROM permissions p WHERE id = $1`, reports),
	}

	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	after := map[string]string{
		"support role":     queryString(t, ctx, pool, `SELECT r::text FROM roles r WHERE id = $1`, support),
		"support mappings": queryString(t, ctx, pool, `SELECT string_agg(rp::text, ',' ORDER BY rp::text) FROM role_permissions rp WHERE role_id = $1`, support),
		"custom perm":      queryString(t, ctx, pool, `SELECT p::text FROM permissions p WHERE id = $1`, reports),
	}
	for k := range before {
		if before[k] != after[k] {
			t.Errorf("%s changed:\n before %q\n after  %q", k, before[k], after[k])
		}
	}
	requireCounts(t, ctx, pool, map[string]int{"permissions": 24, "roles": 4, "role_permissions": 38 + 2})
	if got := rolePermissions(t, ctx, pool)["admin"]; slices.Contains(got, "reports.view") || len(got) != 23 {
		t.Errorf("admin mappings = %v", got)
	}
}

func TestIntegrationSyncHealsDriftInSystemRoles(t *testing.T) {
	ctx, pool := newDB(t)
	service := rbac.NewService(New(pool))
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	exec(t, ctx, pool, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE name = 'admin') AND permission_id = (SELECT id FROM permissions WHERE name = 'roles.manage')`)
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p WHERE r.name = 'editor' AND p.name IN ('content.delete', 'roles.manage')`)
	exec(t, ctx, pool, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE name = 'viewer')`)

	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	requireMatrix(t, ctx, pool)
	requireCounts(t, ctx, pool, map[string]int{"permissions": 23, "roles": 3, "role_permissions": 38})
}

func TestIntegrationSyncKeepsExistingSystemRoleNameAndTouchesRowOnlyOnChange(t *testing.T) {
	ctx, pool := newDB(t)
	service := rbac.NewService(New(pool))
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	exec(t, ctx, pool, `UPDATE roles SET name = 'Admin', description = 'edited by hand' WHERE name = 'admin'`)
	updatedBefore := queryString(t, ctx, pool, `SELECT updated_at::text FROM roles WHERE lower(name) = 'admin'`)
	untouched := queryString(t, ctx, pool, `SELECT r::text FROM roles r WHERE name = 'editor'`)

	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if name := queryString(t, ctx, pool, `SELECT name FROM roles WHERE lower(name) = 'admin'`); name != "Admin" {
		t.Errorf("system role name = %q, want it untouched", name)
	}
	if n := count(t, ctx, pool, "roles"); n != 3 {
		t.Errorf("roles = %d, want 3", n)
	}
	if desc := queryString(t, ctx, pool, `SELECT description FROM roles WHERE lower(name) = 'admin'`); desc != rbac.SystemRoles()[0].Description {
		t.Errorf("description = %q", desc)
	}
	if updatedAfter := queryString(t, ctx, pool, `SELECT updated_at::text FROM roles WHERE lower(name) = 'admin'`); updatedAfter == updatedBefore {
		t.Error("updated_at did not move although the description changed")
	}
	if got := queryString(t, ctx, pool, `SELECT r::text FROM roles r WHERE name = 'editor'`); got != untouched {
		t.Error("unchanged system role row was rewritten")
	}
	requireMatrix(t, ctx, pool)
}

func TestIntegrationReservedRoleNameFailsAndRollsBack(t *testing.T) {
	for _, reserved := range []string{"admin", "ADMIN", "Editor", "viewer", "VIEWER"} {
		t.Run(reserved, func(t *testing.T) {
			ctx, pool := newDB(t)
			custom := insertRole(t, ctx, pool, reserved, false)
			perm := insertPermission(t, ctx, pool, "custom.permission")
			exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2)`, custom, perm)
			before := snapshot(t, ctx, pool)

			err := rbac.NewService(New(pool)).Sync(ctx)
			if !errors.Is(err, rbac.ErrReservedRoleName) || !strings.Contains(err.Error(), strings.ToLower(reserved)) {
				t.Fatalf("error = %v", err)
			}
			// Nothing of the sync survives, not even the roles processed before the conflict.
			requireSnapshot(t, snapshot(t, ctx, pool), before)
			requireCounts(t, ctx, pool, map[string]int{"permissions": 1, "roles": 1, "role_permissions": 1})

			err = rbac.NewService(New(pool)).SyncAndGrantAdmin(ctx, "nobody@example.com")
			if !errors.Is(err, rbac.ErrReservedRoleName) {
				t.Fatalf("grant path error = %v", err)
			}
			requireSnapshot(t, snapshot(t, ctx, pool), before)
		})
	}
}

func TestIntegrationGrantAdminToTheNamedUserOnly(t *testing.T) {
	ctx, pool := newDB(t)
	you := insertUser(t, ctx, pool, "you@example.com", true)
	other := insertUser(t, ctx, pool, "other@example.com", true)
	insertUser(t, ctx, pool, "off@example.com", false)
	service := rbac.NewService(New(pool))

	if err := service.SyncAndGrantAdmin(ctx, "  You@Example.COM "); err != nil {
		t.Fatal(err)
	}
	adminID := queryString(t, ctx, pool, `SELECT id::text FROM roles WHERE name = 'admin' AND is_system`)
	rows := collect(t, ctx, pool, `SELECT user_id::text || '|' || role_id::text FROM user_roles`)
	if want := []string{you + "|" + adminID}; !slices.Equal(rows, want) {
		t.Fatalf("user_roles = %v, want %v", rows, want)
	}
	requireMatrix(t, ctx, pool)

	// Repeat is a no-op, and so is a plain Sync afterwards.
	first := snapshot(t, ctx, pool)
	if err := service.SyncAndGrantAdmin(ctx, "you@example.com"); err != nil {
		t.Fatal(err)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), first)
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	requireSnapshot(t, snapshot(t, ctx, pool), first)
	if n := queryString(t, ctx, pool, `SELECT count(*)::text FROM user_roles WHERE user_id = $1`, other); n != "0" {
		t.Fatalf("other user has %s roles", n)
	}
	requireCounts(t, ctx, pool, map[string]int{"user_roles": 1, "roles": 3, "permissions": 23, "role_permissions": 38})
}

func TestIntegrationUnknownOrInactiveAdminEmailCommitsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		email string
		want  error
	}{
		"unknown email":     {"nobody@example.com", rbac.ErrUserNotFound},
		"inactive user":     {"  OFF@example.com ", rbac.ErrUserInactive},
		"blank email":       {"   ", rbac.ErrUserNotFound},
		"similar lookalike": {"you@example.com.", rbac.ErrUserNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, pool := newDB(t)
			insertUser(t, ctx, pool, "you@example.com", true)
			insertUser(t, ctx, pool, "off@example.com", false)

			err := rbac.NewService(New(pool)).SyncAndGrantAdmin(ctx, tc.email)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			requireCounts(t, ctx, pool, map[string]int{"permissions": 0, "roles": 0, "role_permissions": 0, "user_roles": 0})
		})
	}
}
