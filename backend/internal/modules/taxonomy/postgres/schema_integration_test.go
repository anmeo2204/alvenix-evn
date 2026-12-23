package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type wantColumn struct{ name, typ, nullable, def string }

var wantColumns = map[string][]wantColumn{
	"categories": {
		{"id", "uuid", "NO", "gen_random_uuid()"},
		{"name", "text", "NO", ""},
		{"slug", "text", "NO", ""},
		{"parent_id", "uuid", "YES", ""},
		{"created_at", "timestamp with time zone", "NO", "now()"},
		{"updated_at", "timestamp with time zone", "NO", "now()"},
	},
	"tags": {
		{"id", "uuid", "NO", "gen_random_uuid()"},
		{"name", "text", "NO", ""},
		{"slug", "text", "NO", ""},
		{"created_at", "timestamp with time zone", "NO", "now()"},
		{"updated_at", "timestamp with time zone", "NO", "now()"},
	},
	"content_categories": {
		{"content_id", "uuid", "NO", ""},
		{"category_id", "uuid", "NO", ""},
	},
	"content_tags": {
		{"content_id", "uuid", "NO", ""},
		{"tag_id", "uuid", "NO", ""},
	},
}

// wantConstraint is one named constraint. kind is pg_constraint.contype and
// action is confdeltype for foreign keys ("a" NO ACTION, "c" CASCADE). def is
// the exact pg_get_constraintdef text; contains are fragments for CHECKs.
type wantConstraint struct {
	name, kind, action, def string
	contains                []string
}

var wantConstraints = map[string][]wantConstraint{
	"categories": {
		{name: "categories_name_check", kind: "c", contains: []string{`name ~ '\S'`, "char_length(name) <= 255"}},
		{name: "categories_parent_id_fkey", kind: "f", action: "a", def: "FOREIGN KEY (parent_id) REFERENCES categories(id)"},
		{name: "categories_parent_not_self_check", kind: "c", contains: []string{"parent_id <> id"}},
		{name: "categories_pkey", kind: "p", def: "PRIMARY KEY (id)"},
		{name: "categories_slug_check", kind: "c", contains: []string{"slug ~ '^[a-z0-9-]+$'", "char_length(slug) <= 255"}},
		{name: "categories_slug_key", kind: "u", def: "UNIQUE (slug)"},
	},
	"tags": {
		{name: "tags_name_check", kind: "c", contains: []string{`name ~ '\S'`, "char_length(name) <= 255"}},
		{name: "tags_pkey", kind: "p", def: "PRIMARY KEY (id)"},
		{name: "tags_slug_check", kind: "c", contains: []string{"slug ~ '^[a-z0-9-]+$'", "char_length(slug) <= 255"}},
		{name: "tags_slug_key", kind: "u", def: "UNIQUE (slug)"},
	},
	"content_categories": {
		{name: "content_categories_category_id_fkey", kind: "f", action: "c", def: "FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE CASCADE"},
		{name: "content_categories_content_id_fkey", kind: "f", action: "c", def: "FOREIGN KEY (content_id) REFERENCES contents(id) ON DELETE CASCADE"},
		{name: "content_categories_pkey", kind: "p", def: "PRIMARY KEY (content_id, category_id)"},
	},
	"content_tags": {
		{name: "content_tags_content_id_fkey", kind: "f", action: "c", def: "FOREIGN KEY (content_id) REFERENCES contents(id) ON DELETE CASCADE"},
		{name: "content_tags_pkey", kind: "p", def: "PRIMARY KEY (content_id, tag_id)"},
		{name: "content_tags_tag_id_fkey", kind: "f", action: "c", def: "FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE"},
	},
}

// wantIndexes lists every index of each table: the key indexes behind the
// primary key and unique constraints plus the lookup indexes. unique is the
// CREATE UNIQUE INDEX flag and cols the btree column list.
type wantIndex struct {
	name, cols string
	unique     bool
}

var wantIndexes = map[string][]wantIndex{
	"categories": {
		{"categories_parent_id_idx", "(parent_id)", false},
		{"categories_pkey", "(id)", true},
		{"categories_slug_key", "(slug)", true},
	},
	"tags": {
		{"tags_pkey", "(id)", true},
		{"tags_slug_key", "(slug)", true},
	},
	"content_categories": {
		{"content_categories_category_id_idx", "(category_id)", false},
		{"content_categories_pkey", "(content_id, category_id)", true},
	},
	"content_tags": {
		{"content_tags_pkey", "(content_id, tag_id)", true},
		{"content_tags_tag_id_idx", "(tag_id)", false},
	},
}

// TestIntegrationSchemaCatalog compares the taxonomy tables with the catalog of
// PostgreSQL: the table set, columns, types, nullability and defaults, primary
// keys, foreign keys with their ON DELETE action, CHECK and unique constraints,
// and indexes.
func TestIntegrationSchemaCatalog(t *testing.T) {
	ctx, pool := newBase(t)
	before := baseTables(t, ctx, pool)
	exec(t, ctx, pool, migrationSQL(t, taxonomyMigration, "up"))

	var added []string
	for _, name := range baseTables(t, ctx, pool) {
		if !slices.Contains(before, name) {
			added = append(added, name)
		}
	}
	want := slices.Sorted(slices.Values(taxonomyTables))
	if !slices.Equal(added, want) {
		t.Fatalf("Up added tables %v, want %v", added, want)
	}

	for _, table := range taxonomyTables {
		t.Run(table, func(t *testing.T) {
			requireColumns(t, ctx, pool, table)
			requireConstraints(t, ctx, pool, table)
			requireIndexes(t, ctx, pool, table)
		})
	}
}

func requireColumns(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT column_name, data_type, is_nullable, COALESCE(column_default, '')
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position`, table)
	if err != nil {
		t.Fatalf("column lookup failed: %v", err)
	}
	defer rows.Close()
	var got []wantColumn
	for rows.Next() {
		var c wantColumn
		if err := rows.Scan(&c.name, &c.typ, &c.nullable, &c.def); err != nil {
			t.Fatal("column scan failed")
		}
		got = append(got, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("column lookup failed")
	}
	if !slices.Equal(got, wantColumns[table]) {
		t.Fatalf("columns = %+v\nwant     %+v", got, wantColumns[table])
	}
}

func requireConstraints(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) {
	t.Helper()
	// NOT NULL constraints are listed by PostgreSQL 18 (contype n); they are
	// covered by the nullability check of the columns.
	rows, err := pool.Query(ctx, `SELECT conname, contype::text, trim(confdeltype::text), pg_get_constraintdef(oid)
		FROM pg_constraint WHERE conrelid = to_regclass($1) AND contype IN ('p', 'u', 'c', 'f') ORDER BY conname COLLATE "C"`, table)
	if err != nil {
		t.Fatalf("constraint lookup failed: %v", err)
	}
	defer rows.Close()
	var got []wantConstraint
	for rows.Next() {
		var c wantConstraint
		if err := rows.Scan(&c.name, &c.kind, &c.action, &c.def); err != nil {
			t.Fatal("constraint scan failed")
		}
		got = append(got, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("constraint lookup failed")
	}
	want := wantConstraints[table]
	if len(got) != len(want) {
		t.Fatalf("constraints = %+v\nwant %d named constraints %+v", got, len(want), want)
	}
	for i, w := range want {
		g := got[i]
		if g.name != w.name || g.kind != w.kind || g.action != w.action {
			t.Errorf("constraint %d = %s kind %s action %q, want %s kind %s action %q", i, g.name, g.kind, g.action, w.name, w.kind, w.action)
		}
		if w.def != "" && g.def != w.def {
			t.Errorf("%s = %q, want %q", w.name, g.def, w.def)
		}
		for _, fragment := range w.contains {
			if !strings.Contains(g.def, fragment) {
				t.Errorf("%s = %q, missing %q", w.name, g.def, fragment)
			}
		}
	}
}

func requireIndexes(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = current_schema() AND tablename = $1 ORDER BY indexname COLLATE "C"`, table)
	if err != nil {
		t.Fatalf("index lookup failed: %v", err)
	}
	defer rows.Close()
	type gotIndex struct{ name, def string }
	var got []gotIndex
	for rows.Next() {
		var i gotIndex
		if err := rows.Scan(&i.name, &i.def); err != nil {
			t.Fatal("index scan failed")
		}
		got = append(got, i)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("index lookup failed")
	}
	want := wantIndexes[table]
	if len(got) != len(want) {
		t.Fatalf("indexes = %+v, want %+v", got, want)
	}
	for i, w := range want {
		g := got[i]
		prefix := "CREATE INDEX "
		if w.unique {
			prefix = "CREATE UNIQUE INDEX "
		}
		if g.name != w.name || !strings.HasPrefix(g.def, prefix+w.name+" ON ") || !strings.HasSuffix(g.def, " USING btree "+w.cols) {
			t.Errorf("index %d = %q, want %s%s on %s", i, g.def, prefix, w.name, w.cols)
		}
	}
}

// TestIntegrationMigrationDownUp runs the taxonomy Down only inside this
// test's random schema: it must remove the four taxonomy tables and nothing
// else, and the following Up must succeed and give empty, usable tables.
func TestIntegrationMigrationDownUp(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	base := []string{}
	for _, name := range baseTables(t, ctx, pool) {
		if !slices.Contains(taxonomyTables, name) {
			base = append(base, name)
		}
	}
	for _, name := range []string{"contents", "users", "roles", "permissions", "user_roles", "role_permissions"} {
		if !slices.Contains(base, name) {
			t.Fatalf("%s missing before Down", name)
		}
	}

	userID := insertUser(t, ctx, pool, "keep@example.com")
	contentID := insertContent(t, ctx, pool, "keep")
	roleID := queryString(t, ctx, pool, `INSERT INTO roles (name, is_system) VALUES ('keep', false) RETURNING id::text`)
	permID := queryString(t, ctx, pool, `INSERT INTO permissions (name) VALUES ('keep.read') RETURNING id::text`)
	exec(t, ctx, pool, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1::uuid, $2::uuid)`, roleID, permID)
	exec(t, ctx, pool, `INSERT INTO user_roles (user_id, role_id) VALUES ($1::uuid, $2::uuid)`, userID, roleID)
	category := mustCategory(t, repo, "Linked", "linked", nil)
	tag := mustTag(t, repo, "Linked", "linked")
	if _, err := repo.ReplaceContentCategories(ctx, contentID, []string{category.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReplaceContentTags(ctx, contentID, []string{tag.ID}); err != nil {
		t.Fatal(err)
	}
	kept := map[string]string{}
	for _, table := range []string{"users", "contents", "roles", "permissions", "user_roles", "role_permissions"} {
		kept[table] = tableText(t, ctx, pool, table)
	}

	exec(t, ctx, pool, migrationSQL(t, taxonomyMigration, "down"))
	for _, table := range taxonomyTables {
		if tableExists(t, ctx, pool, table) {
			t.Errorf("%s survived Down", table)
		}
	}
	if got := baseTables(t, ctx, pool); !slices.Equal(got, base) {
		t.Fatalf("tables after Down = %v, want %v", got, base)
	}
	for table, text := range kept {
		if got := tableText(t, ctx, pool, table); got != text {
			t.Errorf("Down changed %s", table)
		}
	}

	exec(t, ctx, pool, migrationSQL(t, taxonomyMigration, "up"))
	exec(t, ctx, pool, migrationSQL(t, sortOrderMigr, "up"))
	for _, table := range taxonomyTables {
		if !tableExists(t, ctx, pool, table) {
			t.Errorf("%s missing after the second Up", table)
		}
		if n := queryInt(t, ctx, pool, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s has %d rows after the second Up", table, n)
		}
	}
	for table, text := range kept {
		if got := tableText(t, ctx, pool, table); got != text {
			t.Errorf("second Up changed %s", table)
		}
	}
	// The recreated schema is usable.
	again := mustCategory(t, repo, "Again", "again", nil)
	if _, err := repo.ReplaceContentCategories(ctx, contentID, []string{again.ID}); err != nil {
		t.Fatalf("replace after Down and Up: %v", err)
	}
}

// TestIntegrationSchemaConstraints writes with raw SQL and expects the database
// itself to refuse every invalid row.
func TestIntegrationSchemaConstraints(t *testing.T) {
	ctx, pool, _ := newRepo(t)
	long := strings.Repeat("a", 256)
	const (
		checkViolation  = "23514"
		uniqueViolation = "23505"
		notNull         = "23502"
		fkViolation     = "23503"
	)
	for _, tc := range []struct {
		name, sql, code, constraint string
		args                        []any
	}{
		{"category slug uppercase", `INSERT INTO categories (name, slug) VALUES ('n', 'Bad')`, checkViolation, "categories_slug_check", nil},
		{"category slug space", `INSERT INTO categories (name, slug) VALUES ('n', 'bad slug')`, checkViolation, "categories_slug_check", nil},
		{"category slug underscore", `INSERT INTO categories (name, slug) VALUES ('n', 'bad_slug')`, checkViolation, "categories_slug_check", nil},
		{"category slug empty", `INSERT INTO categories (name, slug) VALUES ('n', '')`, checkViolation, "categories_slug_check", nil},
		{"category slug trailing newline", "INSERT INTO categories (name, slug) VALUES ('n', E'ok\\n')", checkViolation, "categories_slug_check", nil},
		{"category slug 256", `INSERT INTO categories (name, slug) VALUES ('n', $1)`, checkViolation, "categories_slug_check", []any{long}},
		{"category name empty", `INSERT INTO categories (name, slug) VALUES ('', 's')`, checkViolation, "categories_name_check", nil},
		{"category name spaces", `INSERT INTO categories (name, slug) VALUES ('   ', 's')`, checkViolation, "categories_name_check", nil},
		{"category name tab and newline", "INSERT INTO categories (name, slug) VALUES (E' \\t\\n\\r ', 's')", checkViolation, "categories_name_check", nil},
		{"category name 256", `INSERT INTO categories (name, slug) VALUES ($1, 's')`, checkViolation, "categories_name_check", []any{long}},
		{"category name null", `INSERT INTO categories (name, slug) VALUES (NULL, 's')`, notNull, "", nil},
		{"category slug null", `INSERT INTO categories (name, slug) VALUES ('n', NULL)`, notNull, "", nil},
		{"category parent is itself on insert", `INSERT INTO categories (id, name, slug, parent_id) VALUES ('11111111-1111-4111-8111-111111111111', 'n', 's', '11111111-1111-4111-8111-111111111111')`, checkViolation, "categories_parent_not_self_check", nil},
		{"category parent missing", `INSERT INTO categories (name, slug, parent_id) VALUES ('n', 's', '22222222-2222-4222-8222-222222222222')`, fkViolation, "categories_parent_id_fkey", nil},
		{"tag slug uppercase", `INSERT INTO tags (name, slug) VALUES ('n', 'Bad')`, checkViolation, "tags_slug_check", nil},
		{"tag slug space", `INSERT INTO tags (name, slug) VALUES ('n', 'bad slug')`, checkViolation, "tags_slug_check", nil},
		{"tag slug empty", `INSERT INTO tags (name, slug) VALUES ('n', '')`, checkViolation, "tags_slug_check", nil},
		{"tag slug 256", `INSERT INTO tags (name, slug) VALUES ('n', $1)`, checkViolation, "tags_slug_check", []any{long}},
		{"tag name empty", `INSERT INTO tags (name, slug) VALUES ('', 's')`, checkViolation, "tags_name_check", nil},
		{"tag name spaces", `INSERT INTO tags (name, slug) VALUES ('   ', 's')`, checkViolation, "tags_name_check", nil},
		{"tag name tab and newline", "INSERT INTO tags (name, slug) VALUES (E'\\t\\n', 's')", checkViolation, "tags_name_check", nil},
		{"tag name 256", `INSERT INTO tags (name, slug) VALUES ($1, 's')`, checkViolation, "tags_name_check", []any{long}},
		{"link to missing content", `INSERT INTO content_categories (content_id, category_id) VALUES ('33333333-3333-4333-8333-333333333333', '44444444-4444-4444-8444-444444444444')`, fkViolation, "content_categories_content_id_fkey", nil},
		{"tag link to missing content", `INSERT INTO content_tags (content_id, tag_id) VALUES ('33333333-3333-4333-8333-333333333333', '44444444-4444-4444-8444-444444444444')`, fkViolation, "content_tags_content_id_fkey", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tc.sql, tc.args...)
			if err == nil {
				t.Fatal("the database accepted the row")
			}
			if tc.constraint == "" {
				// NOT NULL: only the SQLSTATE is pinned, the constraint name
				// differs between PostgreSQL versions.
				var pgerr *pgconn.PgError
				if !errors.As(err, &pgerr) || pgerr.Code != tc.code {
					t.Fatalf("error = %v, want SQLSTATE %s", err, tc.code)
				}
				return
			}
			requirePgError(t, err, tc.code, tc.constraint)
		})
	}

	t.Run("boundary values are accepted", func(t *testing.T) {
		longest := strings.Repeat("a", 255)
		exec(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ($1, $1)`, longest)
		exec(t, ctx, pool, `INSERT INTO tags (name, slug) VALUES ($1, $1)`, longest)
		exec(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES (' x ', 'a-1-b')`)
	})

	t.Run("update to its own id as parent", func(t *testing.T) {
		id := queryString(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('self', 'self') RETURNING id::text`)
		_, err := pool.Exec(ctx, `UPDATE categories SET parent_id = id WHERE id = $1::uuid`, id)
		requirePgError(t, err, checkViolation, "categories_parent_not_self_check")
	})

	t.Run("duplicate slug in the same table", func(t *testing.T) {
		exec(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('one', 'dup')`)
		_, err := pool.Exec(ctx, `INSERT INTO categories (name, slug) VALUES ('two', 'dup')`)
		requirePgError(t, err, uniqueViolation, "categories_slug_key")
		exec(t, ctx, pool, `INSERT INTO tags (name, slug) VALUES ('one', 'dup')`)
		_, err = pool.Exec(ctx, `INSERT INTO tags (name, slug) VALUES ('two', 'dup')`)
		requirePgError(t, err, uniqueViolation, "tags_slug_key")
	})

	t.Run("the same slug in categories and tags is accepted", func(t *testing.T) {
		exec(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('Both', 'both')`)
		exec(t, ctx, pool, `INSERT INTO tags (name, slug) VALUES ('Both', 'both')`)
		if n := queryInt(t, ctx, pool, `SELECT (SELECT count(*) FROM categories WHERE slug = 'both') + (SELECT count(*) FROM tags WHERE slug = 'both')`); n != 2 {
			t.Fatalf("rows with slug both = %d, want 2", n)
		}
	})

	t.Run("a parent with children cannot be deleted", func(t *testing.T) {
		parent := queryString(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('parent', 'parent') RETURNING id::text`)
		exec(t, ctx, pool, `INSERT INTO categories (name, slug, parent_id) VALUES ('child', 'child', $1::uuid)`, parent)
		_, err := pool.Exec(ctx, `DELETE FROM categories WHERE id = $1::uuid`, parent)
		requirePgError(t, err, fkViolation, "categories_parent_id_fkey")
	})

	t.Run("a link row is unique per pair", func(t *testing.T) {
		content := insertContent(t, ctx, pool, "pair")
		category := queryString(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('pair', 'pair') RETURNING id::text`)
		exec(t, ctx, pool, `INSERT INTO content_categories (content_id, category_id) VALUES ($1::uuid, $2::uuid)`, content, category)
		_, err := pool.Exec(ctx, `INSERT INTO content_categories (content_id, category_id) VALUES ($1::uuid, $2::uuid)`, content, category)
		requirePgError(t, err, uniqueViolation, "content_categories_pkey")
	})
}
