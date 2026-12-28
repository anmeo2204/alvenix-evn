package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/shared/apperror"
)

// These tests need a dedicated local golang_core_test (see newSchemaPool) and
// skip without it. Each works in its own random schema. Down of the lifecycle
// migration runs only in such a schema, never on shared data.

const (
	lifecycleMigrationPath = "../../../../migrations/20261119000100_content_lifecycle.sql"
	migrationsReadmePath   = "../../../../migrations/README.md"
)

var (
	lcPast     = time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)
	lcSchedule = time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	lcNewTime  = time.Date(2031, 1, 2, 3, 4, 5, 654321000, time.UTC)
	lcStates   = []content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished, content.StatusArchived}
	lcAll      = []content.Transition{
		content.TransitionPublish, content.TransitionSchedule, content.TransitionCancelSchedule,
		content.TransitionUnpublish, content.TransitionArchive, content.TransitionRestore,
	}
)

// slugOf turns a test case name into a valid slug.
func slugOf(name string) string {
	return strings.NewReplacer(" ", "-", "_", "-", "/", "-").Replace(name)
}

// lcInsert inserts a valid row in the given state with backdated timestamps, so
// a later now() is strictly newer and "unchanged" is a meaningful assertion.
func lcInsert(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string, status content.Status) string {
	t.Helper()
	var scheduledAt, publishedAt *time.Time
	switch status {
	case content.StatusScheduled:
		v := lcSchedule
		scheduledAt = &v
	case content.StatusPublished:
		v := lcPast.Add(30 * time.Minute)
		publishedAt = &v
	}
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO contents (title, slug, body, status, scheduled_at, published_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id::text`,
		"Title "+slug, slug, "body "+slug, string(status), scheduledAt, publishedAt, lcPast, lcPast.Add(time.Hour)).Scan(&id)
	if err != nil {
		t.Fatalf("seed %s row: %v", status, err)
	}
	return id
}

// lcSnapshot is the whole stored row as JSON text, soft-deleted or not.
func lcSnapshot(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(ctx, `SELECT row_to_json(c)::text FROM contents c WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatalf("snapshot %s: %v", id, err)
	}
	return s
}

func lcLoad(t *testing.T, ctx context.Context, repo *Repository, id string) content.Content {
	t.Helper()
	c, err := repo.ByID(ctx, id)
	if err != nil {
		t.Fatalf("ByID %s: %v", id, err)
	}
	return c
}

func lcTimeEq(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func lcTimeStr(v *time.Time) string {
	if v == nil {
		return "<nil>"
	}
	return v.Format(time.RFC3339Nano)
}

// lcConsistent fails when the lifecycle fields do not match the status or are
// not UTC. It mirrors the contents_lifecycle_check constraint in Go.
func lcConsistent(t *testing.T, c content.Content) {
	t.Helper()
	if (c.Status == content.StatusScheduled) != (c.ScheduledAt != nil) || (c.Status == content.StatusPublished) != (c.PublishedAt != nil) {
		t.Fatalf("inconsistent lifecycle fields: status %s scheduled_at %s published_at %s", c.Status, lcTimeStr(c.ScheduledAt), lcTimeStr(c.PublishedAt))
	}
	for _, v := range []*time.Time{&c.CreatedAt, &c.UpdatedAt, c.ScheduledAt, c.PublishedAt} {
		if v != nil && v.Location() != time.UTC {
			t.Fatalf("time %v is not UTC", v)
		}
	}
}

// lcIsStatusOneOf reports whether err is the validation error that rejects a
// PATCH status differing from the stored one: exactly status/oneof.
func lcIsStatusOneOf(err error) bool {
	var appErr *apperror.Error
	return errors.As(err, &appErr) && appErr.Kind == apperror.Validation &&
		len(appErr.Fields) == 1 && appErr.Fields[0] == apperror.FieldError{Field: "status", Code: "oneof"}
}

// lcApply runs one transition through the repository.
func lcApply(ctx context.Context, repo *Repository, tr content.Transition, id string, at time.Time) (content.Content, error) {
	switch tr {
	case content.TransitionPublish:
		return repo.Publish(ctx, id)
	case content.TransitionSchedule:
		return repo.Schedule(ctx, id, at)
	case content.TransitionCancelSchedule:
		return repo.CancelSchedule(ctx, id)
	case content.TransitionUnpublish:
		return repo.Unpublish(ctx, id)
	case content.TransitionArchive:
		return repo.Archive(ctx, id)
	case content.TransitionRestore:
		return repo.Restore(ctx, id)
	}
	return content.Content{}, fmt.Errorf("unknown transition %q", tr)
}

// lcUpSetup applies the migrations that precede the lifecycle one.
func lcUpSetup(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{migrationPath, softDeleteMigrationPath} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatal("migration Up failed (details hidden)")
		}
	}
	return ctx, pool
}

func lcApplyMigration(t *testing.T, ctx context.Context, pool *pgxpool.Pool, section string) {
	t.Helper()
	if _, err := pool.Exec(ctx, migrationSQL(t, lifecycleMigrationPath, section)); err != nil {
		t.Fatalf("lifecycle migration %s failed: %v", section, err)
	}
}

// lcLiterals returns the quoted string literals of a constraint definition.
func lcLiterals(def string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(def, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func lcConstraintDef(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) (string, bool) {
	t.Helper()
	var def string
	var validated bool
	err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid), convalidated FROM pg_constraint
		WHERE conname = $1 AND contype = 'c' AND conrelid = to_regclass('contents')`, name).Scan(&def, &validated)
	if err != nil {
		return "", false
	}
	if !validated {
		t.Fatalf("constraint %s is not validated", name)
	}
	return def, true
}

func lcColumns(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT column_name, data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '-')
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'contents'`)
	if err != nil {
		t.Fatal("column lookup failed")
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			t.Fatal("column scan failed")
		}
		out[name] = typ
	}
	return out
}

func lcRequireStatusCheck(t *testing.T, ctx context.Context, pool *pgxpool.Pool, want []string) {
	t.Helper()
	def, ok := lcConstraintDef(t, ctx, pool, "contents_status_check")
	if !ok {
		t.Fatal("contents_status_check missing")
	}
	slices.Sort(want)
	if got := lcLiterals(def); !slices.Equal(got, want) {
		t.Fatalf("contents_status_check allows %v, want %v (%s)", got, want, def)
	}
}

// TestLifecycleMigrationDocumentsDownLoss needs no database.
func TestLifecycleMigrationDocumentsDownLoss(t *testing.T) {
	raw, err := os.ReadFile(lifecycleMigrationPath)
	if err != nil {
		t.Fatal("cannot read lifecycle migration")
	}
	text := string(raw)
	if strings.Count(text, "-- +goose Up") != 1 || strings.Count(text, "-- +goose Down") != 1 {
		t.Fatal("migration needs exactly one Up and one Down annotation")
	}
	up, down, _ := strings.Cut(text, "-- +goose Down")
	for _, section := range []string{up, down} {
		if !strings.Contains(section, "Down loses lifecycle information") {
			t.Fatal("Up and Down sections must both state that Down loses lifecycle information")
		}
	}
	// The status rewrite must run before the CHECK and the columns go away.
	rewrite := strings.Index(down, "UPDATE contents SET status = 'draft'")
	dropColumns := strings.Index(down, "DROP COLUMN")
	dropStatusCheck := strings.Index(down, "DROP CONSTRAINT contents_status_check")
	if rewrite < 0 || dropColumns < 0 || dropStatusCheck < 0 || rewrite > dropColumns || rewrite > dropStatusCheck {
		t.Fatal("Down must rewrite scheduled/archived rows before dropping the constraint and columns")
	}
	readme, err := os.ReadFile(migrationsReadmePath)
	if err != nil {
		t.Fatal("cannot read migrations README")
	}
	var bullet string
	for _, line := range strings.Split(string(readme), "\n") {
		if strings.Contains(line, "20261119000100_content_lifecycle.sql") {
			bullet += line
		}
	}
	if !strings.Contains(bullet, "Down") || !strings.Contains(bullet, "vòng đời") {
		t.Fatalf("migrations/README.md must say that Down loses lifecycle information: %q", bullet)
	}
}

// TestLifecycleMigrationSchema checks C1 through the PostgreSQL catalog.
func TestLifecycleMigrationSchema(t *testing.T) {
	ctx, pool := lcUpSetup(t)
	lcApplyMigration(t, ctx, pool, "up")

	lcRequireStatusCheck(t, ctx, pool, []string{"archived", "draft", "published", "scheduled"})

	cols := lcColumns(t, ctx, pool)
	for _, name := range []string{"scheduled_at", "published_at"} {
		if cols[name] != "timestamp with time zone YES -" {
			t.Fatalf("column %s = %q, want nullable timestamptz without default", name, cols[name])
		}
	}
	if len(cols) != 10 {
		t.Fatalf("columns after Up: %v", cols)
	}

	def, ok := lcConstraintDef(t, ctx, pool, "contents_lifecycle_check")
	if !ok {
		t.Fatal("contents_lifecycle_check missing")
	}
	for _, part := range []string{"scheduled_at", "published_at", "'scheduled'", "'published'"} {
		if !strings.Contains(def, part) {
			t.Fatalf("contents_lifecycle_check %q lacks %s", def, part)
		}
	}

	var indexName, column1, column2, predicate string
	var columnCount int
	var unique bool
	err := pool.QueryRow(ctx, `SELECT c.relname, i.indnatts, i.indisunique,
			pg_get_indexdef(i.indexrelid, 1, true), pg_get_indexdef(i.indexrelid, 2, true),
			coalesce(pg_get_expr(i.indpred, i.indrelid), '')
		FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		WHERE i.indexrelid = to_regclass('contents_scheduled_at_idx')`).Scan(&indexName, &columnCount, &unique, &column1, &column2, &predicate)
	if err != nil {
		t.Fatalf("contents_scheduled_at_idx lookup: %v", err)
	}
	normalized := strings.Join(strings.Fields(strings.NewReplacer("::text", "", "(", " ", ")", " ").Replace(predicate)), " ")
	if columnCount != 2 || unique || column1 != "scheduled_at" || column2 != "id" || normalized != "status = 'scheduled' AND deleted_at IS NULL" {
		t.Fatalf("index %s: %d columns (%s, %s), unique %v, predicate %q", indexName, columnCount, column1, column2, unique, predicate)
	}

	// Existing constraint and index stay.
	var present int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'contents_slug_key' AND contype = 'u' AND conrelid = to_regclass('contents')`).Scan(&present); err != nil || present != 1 {
		t.Fatalf("contents_slug_key changed (%d, %v)", present, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_index WHERE indexrelid = to_regclass('contents_status_created_at_idx')`).Scan(&present); err != nil || present != 1 {
		t.Fatalf("contents_status_created_at_idx changed (%d, %v)", present, err)
	}
}

// TestLifecycleMigrationBackfill checks C2: rows that exist before Up keep
// their old columns, published rows get published_at = updated_at and drafts
// stay NULL in both new columns.
func TestLifecycleMigrationBackfill(t *testing.T) {
	ctx, pool := lcUpSetup(t)
	type seed struct{ slug, status string }
	seeds := []seed{{"old-draft", "draft"}, {"old-published", "published"}, {"old-published-two", "published"}, {"old-deleted-published", "published"}}
	ids := map[string]string{}
	for i, s := range seeds {
		created := lcPast.Add(time.Duration(i) * time.Hour)
		updated := lcPast.Add(time.Duration(10+i) * time.Hour).Add(789 * time.Microsecond)
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO contents (title, slug, body, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
			"Title "+s.slug, s.slug, "body "+s.slug, s.status, created, updated).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", s.slug, err)
		}
		ids[s.slug] = id
	}
	if _, err := pool.Exec(ctx, `UPDATE contents SET deleted_at = now() WHERE slug = 'old-deleted-published'`); err != nil {
		t.Fatal(err)
	}
	oldColumns := func() string {
		var out string
		err := pool.QueryRow(ctx, `SELECT string_agg(row_to_json(c)::text, E'\n' ORDER BY slug) FROM
			(SELECT id, title, slug, body, status, created_at, updated_at, deleted_at FROM contents) c`).Scan(&out)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := oldColumns()

	lcApplyMigration(t, ctx, pool, "up")

	if after := oldColumns(); after != before {
		t.Fatalf("Up changed existing columns:\n got %s\nwant %s", after, before)
	}
	for _, s := range seeds {
		var publishedAt, scheduledAt *time.Time
		var updatedAt time.Time
		if err := pool.QueryRow(ctx, `SELECT published_at, scheduled_at, updated_at FROM contents WHERE id = $1`, ids[s.slug]).Scan(&publishedAt, &scheduledAt, &updatedAt); err != nil {
			t.Fatal(err)
		}
		if scheduledAt != nil {
			t.Fatalf("%s: scheduled_at = %v, want NULL", s.slug, scheduledAt)
		}
		switch s.status {
		case "published":
			if publishedAt == nil || !publishedAt.Equal(updatedAt) {
				t.Fatalf("%s: published_at = %s, want updated_at %s", s.slug, lcTimeStr(publishedAt), updatedAt)
			}
		default:
			if publishedAt != nil {
				t.Fatalf("%s: published_at = %v, want NULL", s.slug, publishedAt)
			}
		}
	}
}

// TestLifecycleChecksRejectInvalidRows checks C3 with direct SQL, and that the
// matching valid rows are accepted.
func TestLifecycleChecksRejectInvalidRows(t *testing.T) {
	ctx, pool, _ := newRepo(t)
	for _, tc := range []struct {
		name       string
		status     string
		scheduled  bool
		published  bool
		constraint string
	}{
		{"status outside the four", "bogus", false, false, "contents_status_check"},
		{"scheduled without scheduled_at", "scheduled", false, false, "contents_lifecycle_check"},
		{"draft with scheduled_at", "draft", true, false, "contents_lifecycle_check"},
		{"published without published_at", "published", false, false, "contents_lifecycle_check"},
		{"archived with published_at", "archived", false, true, "contents_lifecycle_check"},
		{"draft with published_at", "draft", false, true, "contents_lifecycle_check"},
		{"scheduled with published_at", "scheduled", true, true, "contents_lifecycle_check"},
		{"published with scheduled_at", "published", true, true, "contents_lifecycle_check"},
		{"archived with scheduled_at", "archived", true, false, "contents_lifecycle_check"},
	} {
		var scheduledAt, publishedAt *time.Time
		if tc.scheduled {
			scheduledAt = &lcSchedule
		}
		if tc.published {
			publishedAt = &lcPast
		}
		_, err := pool.Exec(ctx, `INSERT INTO contents (title, slug, status, scheduled_at, published_at) VALUES ('t', $1, $2, $3, $4)`,
			slugOf(tc.name), tc.status, scheduledAt, publishedAt)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != tc.constraint {
			t.Errorf("%s: want check violation of %s, got %v", tc.name, tc.constraint, err)
		}
	}
	// Direct UPDATEs that break the invariant are rejected too.
	id := lcInsert(t, ctx, pool, "valid-draft", content.StatusDraft)
	for name, sql := range map[string]string{
		"status scheduled alone": `UPDATE contents SET status = 'scheduled' WHERE id = $1`,
		"status published alone": `UPDATE contents SET status = 'published' WHERE id = $1`,
		"scheduled_at alone":     `UPDATE contents SET scheduled_at = now() WHERE id = $1`,
		"published_at alone":     `UPDATE contents SET published_at = now() WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, sql, id); err == nil {
			t.Errorf("%s accepted by the database", name)
		}
	}
	for _, status := range lcStates {
		lcInsert(t, ctx, pool, "valid-"+string(status)+"-again", status)
	}
}

// TestLifecycleMigrationDownUp checks C4 inside a random schema.
func TestLifecycleMigrationDownUp(t *testing.T) {
	ctx, pool := lcUpSetup(t)
	lcApplyMigration(t, ctx, pool, "up")
	ids := map[content.Status]string{}
	for _, status := range lcStates {
		ids[status] = lcInsert(t, ctx, pool, "row-"+string(status), status)
	}
	// Columns that must survive Down: everything except status and the two new ones.
	kept := func() string {
		var out string
		err := pool.QueryRow(ctx, `SELECT string_agg(row_to_json(c)::text, E'\n' ORDER BY slug) FROM
			(SELECT id, title, slug, body, created_at, updated_at, deleted_at FROM contents) c`).Scan(&out)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := kept()

	lcApplyMigration(t, ctx, pool, "down")

	cols := lcColumns(t, ctx, pool)
	if _, ok := cols["scheduled_at"]; ok || len(cols) != 8 {
		t.Fatalf("columns after Down: %v", cols)
	}
	if _, ok := cols["published_at"]; ok {
		t.Fatalf("published_at survived Down: %v", cols)
	}
	for status, want := range map[content.Status]string{
		content.StatusDraft: "draft", content.StatusScheduled: "draft", content.StatusPublished: "published", content.StatusArchived: "draft",
	} {
		var got string
		if err := pool.QueryRow(ctx, `SELECT status FROM contents WHERE id = $1`, ids[status]).Scan(&got); err != nil || got != want {
			t.Fatalf("%s row after Down: status %q (%v), want %q", status, got, err, want)
		}
	}
	if after := kept(); after != before {
		t.Fatalf("Down changed other columns:\n got %s\nwant %s", after, before)
	}
	lcRequireStatusCheck(t, ctx, pool, []string{"draft", "published"})
	if _, ok := lcConstraintDef(t, ctx, pool, "contents_lifecycle_check"); ok {
		t.Fatal("contents_lifecycle_check survived Down")
	}
	var index *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('contents_scheduled_at_idx')::text`).Scan(&index); err != nil || index != nil {
		t.Fatalf("contents_scheduled_at_idx survived Down (%v, %v)", index, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO contents (title, slug, status) VALUES ('t', 'after-down', 'archived')`); err == nil {
		t.Fatal("archived accepted by the restored 2-value check")
	}

	lcApplyMigration(t, ctx, pool, "up")
	lcRequireStatusCheck(t, ctx, pool, []string{"archived", "draft", "published", "scheduled"})
	var publishedAt, updatedAt time.Time
	if err := pool.QueryRow(ctx, `SELECT published_at, updated_at FROM contents WHERE id = $1`, ids[content.StatusPublished]).Scan(&publishedAt, &updatedAt); err != nil || !publishedAt.Equal(updatedAt) {
		t.Fatalf("published row after second Up: published_at %v updated_at %v (%v)", publishedAt, updatedAt, err)
	}
	if after := kept(); after != before {
		t.Fatalf("second Up changed other columns:\n got %s\nwant %s", after, before)
	}
}

// lcExpectation is the transition table of the spec, written out independently
// of content.Transition.Sources.
type lcExpectation struct {
	sources   []content.Status
	to        content.Status
	scheduled string // "at" (the given time) or "null"
	published string // "now" or "null"
}

var lcTable = map[content.Transition]lcExpectation{
	content.TransitionPublish:        {[]content.Status{content.StatusDraft, content.StatusScheduled}, content.StatusPublished, "null", "now"},
	content.TransitionSchedule:       {[]content.Status{content.StatusDraft, content.StatusScheduled}, content.StatusScheduled, "at", "null"},
	content.TransitionCancelSchedule: {[]content.Status{content.StatusScheduled}, content.StatusDraft, "null", "null"},
	content.TransitionUnpublish:      {[]content.Status{content.StatusPublished}, content.StatusDraft, "null", "null"},
	content.TransitionArchive:        {[]content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished}, content.StatusArchived, "null", "null"},
	content.TransitionRestore:        {[]content.Status{content.StatusArchived}, content.StatusDraft, "null", "null"},
}

// TestLifecycleTransitionsMatrix checks C5 over all 6 transitions x 4 states.
func TestLifecycleTransitionsMatrix(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	if len(lcTable) != len(lcAll) {
		t.Fatal("transition table is incomplete")
	}
	for _, tr := range lcAll {
		want := lcTable[tr]
		if got := tr.Sources(); !slices.Equal(got, want.sources) {
			t.Fatalf("%s shared source table = %v, spec = %v", tr, got, want.sources)
		}
		for _, from := range lcStates {
			name := string(tr) + "/" + string(from)
			id := lcInsert(t, ctx, pool, slugOf(name), from)
			before := lcSnapshot(t, ctx, pool, id)
			start := lcLoad(t, ctx, repo, id)

			got, err := lcApply(ctx, repo, tr, id, lcNewTime)
			if !slices.Contains(want.sources, from) {
				if !errors.Is(err, content.ErrInvalidState) || errors.Is(err, content.ErrNotFound) {
					t.Fatalf("%s: error = %v, want ErrInvalidState", name, err)
				}
				if after := lcSnapshot(t, ctx, pool, id); after != before {
					t.Fatalf("%s: rejected transition changed the row:\n got %s\nwant %s", name, after, before)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			lcConsistent(t, got)
			if stored := lcLoad(t, ctx, repo, id); !stored.UpdatedAt.Equal(got.UpdatedAt) || stored.Status != got.Status ||
				!lcTimeEq(stored.ScheduledAt, got.ScheduledAt) || !lcTimeEq(stored.PublishedAt, got.PublishedAt) {
				t.Fatalf("%s: returned row %+v differs from stored row %+v", name, got, stored)
			}
			if got.Status != want.to {
				t.Fatalf("%s: status = %s, want %s", name, got.Status, want.to)
			}
			if !got.UpdatedAt.After(start.UpdatedAt) {
				t.Fatalf("%s: updated_at %v not newer than %v", name, got.UpdatedAt, start.UpdatedAt)
			}
			if got.ID != start.ID || got.Title != start.Title || got.Slug != start.Slug || got.Body != start.Body || !got.CreatedAt.Equal(start.CreatedAt) {
				t.Fatalf("%s: transition changed other columns: %+v -> %+v", name, start, got)
			}
			switch want.scheduled {
			case "null":
				if got.ScheduledAt != nil {
					t.Fatalf("%s: scheduled_at = %s, want NULL", name, lcTimeStr(got.ScheduledAt))
				}
			case "at":
				if got.ScheduledAt == nil || !got.ScheduledAt.Equal(lcNewTime) {
					t.Fatalf("%s: scheduled_at = %s, want %s", name, lcTimeStr(got.ScheduledAt), lcNewTime)
				}
			}
			switch want.published {
			case "null":
				if got.PublishedAt != nil {
					t.Fatalf("%s: published_at = %s, want NULL", name, lcTimeStr(got.PublishedAt))
				}
			case "now":
				// published_at and updated_at are both now() of the same statement.
				if got.PublishedAt == nil || !got.PublishedAt.Equal(got.UpdatedAt) {
					t.Fatalf("%s: published_at = %s, want updated_at %s", name, lcTimeStr(got.PublishedAt), got.UpdatedAt)
				}
			}
		}
	}
}

// TestLifecycleTransitionNotFound checks C6: a missing or soft-deleted entry is
// ErrNotFound for every transition, also from states that would be invalid, and
// the stored row does not change.
func TestLifecycleTransitionNotFound(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	const missing = "99999999-9999-4999-8999-999999999999"
	for _, tr := range lcAll {
		if _, err := lcApply(ctx, repo, tr, missing, lcNewTime); !errors.Is(err, content.ErrNotFound) || errors.Is(err, content.ErrInvalidState) {
			t.Fatalf("%s on a missing id: %v", tr, err)
		}
		for _, from := range lcStates {
			name := "deleted-" + string(tr) + "-" + string(from)
			id := lcInsert(t, ctx, pool, name, from)
			if _, err := pool.Exec(ctx, `UPDATE contents SET deleted_at = now() WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
			before := lcSnapshot(t, ctx, pool, id)
			if _, err := lcApply(ctx, repo, tr, id, lcNewTime); !errors.Is(err, content.ErrNotFound) || errors.Is(err, content.ErrInvalidState) {
				t.Fatalf("%s: error = %v, want ErrNotFound", name, err)
			}
			if after := lcSnapshot(t, ctx, pool, id); after != before {
				t.Fatalf("%s: the soft-deleted row changed:\n got %s\nwant %s", name, after, before)
			}
		}
	}
}

// lcRace starts both functions together and returns their errors.
func lcRace(a, b func() error) (errA, errB error) {
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(2)
	done.Add(2)
	go func() { defer done.Done(); ready.Done(); <-start; errA = a() }()
	go func() { defer done.Done(); ready.Done(); <-start; errB = b() }()
	ready.Wait()
	close(start)
	done.Wait()
	return errA, errB
}

// TestLifecycleConcurrentTransitions checks C8 over at least 20 iterations per
// case. Row locks serialize the two statements; the loser re-evaluates its
// status condition and reports ErrInvalidState.
//
// Pairs whose two transitions exclude each other (the same transition twice,
// whose target is not one of its own sources) always give exactly one success.
// The two pairs below are not exclusive in the transition table: publish
// followed by archive both succeed (archive is valid from published), and
// cancel-schedule followed by publish both succeed (publish is valid from
// draft). For them the test asserts exactly the outcomes that some serial
// order allows.
func TestLifecycleConcurrentTransitions(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	const iterations = 25
	call := func(tr content.Transition, id string) func() error {
		return func() error { _, err := lcApply(ctx, repo, tr, id, lcNewTime); return err }
	}
	final := func(id string) content.Content {
		c := lcLoad(t, ctx, repo, id)
		lcConsistent(t, c)
		return c
	}
	n := 0
	seed := func(prefix string, status content.Status) string {
		n++
		return lcInsert(t, ctx, pool, fmt.Sprintf("%s-%d", prefix, n), status)
	}

	for _, tc := range []struct {
		name string
		from content.Status
		a, b content.Transition
		to   content.Status
	}{
		{"publish twice", content.StatusDraft, content.TransitionPublish, content.TransitionPublish, content.StatusPublished},
		{"archive twice", content.StatusDraft, content.TransitionArchive, content.TransitionArchive, content.StatusArchived},
		{"cancel-schedule twice", content.StatusScheduled, content.TransitionCancelSchedule, content.TransitionCancelSchedule, content.StatusDraft},
		{"restore twice", content.StatusArchived, content.TransitionRestore, content.TransitionRestore, content.StatusDraft},
		{"unpublish twice", content.StatusPublished, content.TransitionUnpublish, content.TransitionUnpublish, content.StatusDraft},
	} {
		for i := 0; i < iterations; i++ {
			id := seed("excl", tc.from)
			errA, errB := lcRace(call(tc.a, id), call(tc.b, id))
			if (errA == nil) == (errB == nil) {
				t.Fatalf("%s #%d: errors %v and %v, want exactly one success", tc.name, i, errA, errB)
			}
			if loser := errors.Join(errA, errB); !errors.Is(loser, content.ErrInvalidState) || errors.Is(loser, content.ErrNotFound) {
				t.Fatalf("%s #%d: loser error = %v, want ErrInvalidState", tc.name, i, loser)
			}
			if c := final(id); c.Status != tc.to {
				t.Fatalf("%s #%d: final status %s, want %s", tc.name, i, c.Status, tc.to)
			}
		}
	}

	var publishFirst, archiveFirst, cancelFirst, publishWonCancel int
	for i := 0; i < iterations; i++ {
		// publish vs archive from draft: archive is valid after publish, so it
		// always succeeds; publish fails only when archive ran first.
		id := seed("pub-arch", content.StatusDraft)
		errPublish, errArchive := lcRace(call(content.TransitionPublish, id), call(content.TransitionArchive, id))
		if errArchive != nil {
			t.Fatalf("publish vs archive #%d: archive failed: %v", i, errArchive)
		}
		switch {
		case errPublish == nil:
			publishFirst++
		case errors.Is(errPublish, content.ErrInvalidState):
			archiveFirst++
		default:
			t.Fatalf("publish vs archive #%d: publish error %v", i, errPublish)
		}
		if c := final(id); c.Status != content.StatusArchived {
			t.Fatalf("publish vs archive #%d: final status %s, want archived", i, c.Status)
		}

		// cancel-schedule vs publish from scheduled: publish is valid from
		// scheduled and from the draft that cancel produces, so it always
		// succeeds; cancel fails only when publish ran first.
		id = seed("cancel-pub", content.StatusScheduled)
		errCancel, errPublish := lcRace(call(content.TransitionCancelSchedule, id), call(content.TransitionPublish, id))
		if errPublish != nil {
			t.Fatalf("cancel-schedule vs publish #%d: publish failed: %v", i, errPublish)
		}
		switch {
		case errCancel == nil:
			cancelFirst++
		case errors.Is(errCancel, content.ErrInvalidState):
			publishWonCancel++
		default:
			t.Fatalf("cancel-schedule vs publish #%d: cancel error %v", i, errCancel)
		}
		if c := final(id); c.Status != content.StatusPublished || c.ScheduledAt != nil || c.PublishedAt == nil {
			t.Fatalf("cancel-schedule vs publish #%d: final row %+v", i, c)
		}
	}
	t.Logf("publish/archive: publish first %d, archive first %d; cancel/publish: cancel first %d, publish first %d",
		publishFirst, archiveFirst, cancelFirst, publishWonCancel)
}

// TestLifecycleLegacyWritePaths checks that POST/PATCH (Create/Update) keep the
// lifecycle fields consistent and never violate the CHECK. Since P08.2 Update
// never changes the status: content becomes published, and returns to draft,
// through the transitions, and a PATCH status that differs from the stored one
// is rejected with status/oneof.
func TestLifecycleLegacyWritePaths(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)

	draft, err := repo.Create(ctx, content.Content{Title: "d", Slug: "legacy-draft", Status: content.StatusDraft})
	if err != nil || draft.ScheduledAt != nil || draft.PublishedAt != nil {
		t.Fatalf("draft Create: %+v %v", draft, err)
	}
	created, err := repo.Create(ctx, content.Content{Title: "p", Slug: "legacy-published", Status: content.StatusPublished})
	if err != nil {
		t.Fatal(err)
	}
	lcConsistent(t, created)
	if created.PublishedAt == nil || !created.PublishedAt.Equal(created.CreatedAt) {
		t.Fatalf("published Create: published_at %s, created_at %v", lcTimeStr(created.PublishedAt), created.CreatedAt)
	}

	// Draft -> published sets published_at.
	published, err := service.Publish(ctx, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	lcConsistent(t, published)
	if published.PublishedAt == nil || !published.PublishedAt.Equal(published.UpdatedAt) {
		t.Fatalf("publish: published_at %s, updated_at %v", lcTimeStr(published.PublishedAt), published.UpdatedAt)
	}

	// Title-only and repeated status keep the stored published_at value.
	known := lcPast.Add(5 * time.Hour)
	if _, err := pool.Exec(ctx, `UPDATE contents SET published_at = $2, updated_at = $3 WHERE id = $1`, published.ID, known, lcPast.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]content.UpdateInput{
		"title only":          {Title: str("new title")},
		"slug and body":       {Slug: str("legacy-draft-renamed"), Body: str("new body")},
		"published again":     {Status: str("published")},
		"title and published": {Title: str("another title"), Status: str("published")},
	} {
		got, err := service.Update(ctx, published.ID, in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		lcConsistent(t, got)
		if got.Status != content.StatusPublished || got.PublishedAt == nil || !got.PublishedAt.Equal(known) {
			t.Fatalf("%s: published_at = %s, want %v kept", name, lcTimeStr(got.PublishedAt), known)
		}
		if !got.UpdatedAt.After(lcPast.Add(6 * time.Hour)) {
			t.Fatalf("%s: updated_at not advanced", name)
		}
	}

	// PATCH cannot move it back to draft: the row stays published.
	beforeReject := lcSnapshot(t, ctx, pool, published.ID)
	if _, err := service.Update(ctx, published.ID, content.UpdateInput{Status: str("draft")}); !lcIsStatusOneOf(err) {
		t.Fatalf("PATCH published to draft: %v, want 400 status/oneof", err)
	}
	if lcSnapshot(t, ctx, pool, published.ID) != beforeReject {
		t.Fatal("rejected PATCH changed the row")
	}

	// Back to draft clears it; publishing again sets a new value.
	back, err := service.Unpublish(ctx, published.ID)
	if err != nil {
		t.Fatal(err)
	}
	lcConsistent(t, back)
	if back.Status != content.StatusDraft || back.PublishedAt != nil || back.ScheduledAt != nil {
		t.Fatalf("unpublish: %+v", back)
	}
	again, err := service.Publish(ctx, published.ID)
	if err != nil {
		t.Fatal(err)
	}
	lcConsistent(t, again)
	if again.PublishedAt == nil || !again.PublishedAt.After(known) {
		t.Fatalf("second publish: published_at %s not newer than %v", lcTimeStr(again.PublishedAt), known)
	}

	// Rows already scheduled or archived stay valid under legacy writes. A
	// PATCH status that differs from the stored one is rejected (400
	// status/oneof) and leaves the row byte for byte unchanged.
	for _, tc := range []struct {
		name   string
		from   content.Status
		in     content.UpdateInput
		status content.Status
		reject bool
	}{
		{"scheduled title only", content.StatusScheduled, content.UpdateInput{Title: str("t")}, content.StatusScheduled, false},
		{"scheduled same status", content.StatusScheduled, content.UpdateInput{Status: str("scheduled")}, content.StatusScheduled, false},
		{"scheduled to published", content.StatusScheduled, content.UpdateInput{Status: str("published")}, content.StatusScheduled, true},
		{"scheduled to draft", content.StatusScheduled, content.UpdateInput{Status: str("draft")}, content.StatusScheduled, true},
		{"archived title only", content.StatusArchived, content.UpdateInput{Body: str("b")}, content.StatusArchived, false},
		{"archived same status", content.StatusArchived, content.UpdateInput{Status: str("archived")}, content.StatusArchived, false},
		{"archived to draft", content.StatusArchived, content.UpdateInput{Status: str("draft")}, content.StatusArchived, true},
		{"archived to published", content.StatusArchived, content.UpdateInput{Status: str("published")}, content.StatusArchived, true},
	} {
		id := lcInsert(t, ctx, pool, slugOf(tc.name), tc.from)
		if tc.reject {
			before := lcSnapshot(t, ctx, pool, id)
			if _, err := service.Update(ctx, id, tc.in); !lcIsStatusOneOf(err) {
				t.Fatalf("%s: %v, want 400 status/oneof", tc.name, err)
			}
			if lcSnapshot(t, ctx, pool, id) != before {
				t.Fatalf("%s: rejected PATCH changed the row", tc.name)
			}
			continue
		}
		got, err := service.Update(ctx, id, tc.in)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		lcConsistent(t, got)
		if got.Status != tc.status {
			t.Fatalf("%s: status %s, want %s", tc.name, got.Status, tc.status)
		}
		if tc.name == "scheduled title only" && (got.ScheduledAt == nil || !got.ScheduledAt.Equal(lcSchedule)) {
			t.Fatalf("%s: scheduled_at %s, want %v kept", tc.name, lcTimeStr(got.ScheduledAt), lcSchedule)
		}
	}

	// List and ByID read the lifecycle columns; soft delete keeps them valid.
	list, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 100, Sort: content.SortTitle, Order: content.OrderAsc, Status: content.StatusPublished})
	if err != nil || len(list.Items) == 0 {
		t.Fatalf("List published: %+v %v", list, err)
	}
	for _, c := range list.Items {
		lcConsistent(t, c)
		if c.PublishedAt == nil {
			t.Fatalf("listed published row %s has no published_at", c.ID)
		}
	}
	for _, status := range lcStates {
		id := lcInsert(t, ctx, pool, "to-delete-"+string(status), status)
		if err := repo.Delete(ctx, id); err != nil {
			t.Fatalf("soft delete %s: %v", status, err)
		}
	}
}
