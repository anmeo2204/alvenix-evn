package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/shared/apperror"
)

const (
	migrationPath           = "../../../../migrations/20261114000100_content.sql"
	softDeleteMigrationPath = "../../../../migrations/20261117000100_content_soft_delete.sql"
)

// newSchemaPool is opt-in only: it needs a dedicated local golang_core_test
// database and works in a disposable random schema that it drops afterwards.
// It never touches public and never runs Down on shared data. The returned
// pool has search_path set to that schema; no migration is applied yet.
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
	schema := pgx.Identifier{"content_test_" + strings.ToLower(rand.Text())}.Sanitize()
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

// migrationSQL returns the Goose Up or Down section of one content migration.
func migrationSQL(t *testing.T, path, section string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read content migration")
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

func newRepo(t *testing.T) (context.Context, *pgxpool.Pool, *Repository) {
	t.Helper()
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{migrationPath, softDeleteMigrationPath, lifecycleMigrationPath, "../../../../migrations/20261120000100_media.sql", "../../../../migrations/20261123000100_content_publish_retry.sql"} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatal("migration Up failed (details hidden)")
		}
	}
	return ctx, pool, New(pool)
}

func tableExists(t *testing.T, ctx context.Context, pool *pgxpool.Pool) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('contents') IS NOT NULL`).Scan(&exists); err != nil {
		t.Fatal("table lookup failed")
	}
	return exists
}

// TestMigrationUpDown covers the v1 migration alone.
func TestMigrationUpDown(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	if _, err := pool.Exec(ctx, migrationSQL(t, migrationPath, "up")); err != nil {
		t.Fatalf("migration Up failed: %v", err)
	}
	var unique int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'contents_slug_key' AND contype = 'u' AND conrelid = to_regclass('contents')`).Scan(&unique)
	if err != nil || unique != 1 {
		t.Fatalf("named unique constraint on slug missing (%d, %v)", unique, err)
	}
	rows, err := pool.Query(ctx, `SELECT column_name, data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'contents'`)
	if err != nil {
		t.Fatal("column lookup failed")
	}
	types := map[string]string{}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			t.Fatal("column scan failed")
		}
		types[name] = typ
	}
	rows.Close()
	for _, col := range []string{"created_at", "updated_at"} {
		if types[col] != "timestamp with time zone" {
			t.Fatalf("%s type = %q", col, types[col])
		}
	}
	if types["id"] != "uuid" || len(types) != 7 {
		t.Fatalf("unexpected columns: %v", types)
	}
	if _, err := pool.Exec(ctx, migrationSQL(t, migrationPath, "down")); err != nil {
		t.Fatalf("migration Down failed: %v", err)
	}
	if tableExists(t, ctx, pool) {
		t.Fatal("contents survived Down")
	}
	// Up must work again after Down.
	if _, err := pool.Exec(ctx, migrationSQL(t, migrationPath, "up")); err != nil || !tableExists(t, ctx, pool) {
		t.Fatalf("second Up failed: %v", err)
	}
}

func TestCreateAndGet(t *testing.T) {
	ctx, _, repo := newRepo(t)
	service := content.NewService(repo)
	before := time.Now().Add(-time.Minute)
	created, err := service.Create(ctx, content.CreateInput{Title: "  First post ", Slug: "first-post"})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.ID) != 36 || created.Title != "First post" || created.Status != content.StatusDraft || created.Body != "" {
		t.Fatalf("created: %+v", created)
	}
	for _, ts := range []time.Time{created.CreatedAt, created.UpdatedAt} {
		if ts.Location() != time.UTC || ts.Before(before) || ts.After(time.Now().Add(time.Minute)) {
			t.Fatalf("timestamp %v (%v)", ts, ts.Location())
		}
	}
	got, err := service.Get(ctx, strings.ToUpper(created.ID))
	if err != nil || got != created {
		t.Fatalf("get: %+v %v (want %+v)", got, err, created)
	}
	// POST creates drafts only: any other status is rejected and nothing is
	// stored. A published row is made through the repository here.
	for _, status := range []string{"published", "scheduled", "archived", "foo"} {
		_, err := service.Create(ctx, content.CreateInput{Title: "x", Slug: "rejected-" + status, Status: status})
		var rejected *apperror.Error
		if !errors.As(err, &rejected) || rejected.Kind != apperror.Validation || len(rejected.Fields) != 1 || rejected.Fields[0] != (apperror.FieldError{Field: "status", Code: "oneof"}) {
			t.Fatalf("service.Create status %q: %v, want status/oneof", status, err)
		}
	}
	if res, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: content.OrderAsc}); err != nil || res.Total != 1 {
		t.Fatalf("rows after rejected creates: %+v %v", res, err)
	}
	published, err := repo.Create(ctx, content.Content{Title: "ü", Slug: "second", Body: "multi\nline ✓", Status: content.StatusPublished})
	if err != nil || published.Status != content.StatusPublished || published.Body != "multi\nline ✓" || published.Title != "ü" {
		t.Fatalf("published: %+v %v", published, err)
	}

	_, err = service.Get(ctx, "00000000-0000-4000-8000-000000000000")
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.NotFound || !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("missing id: %v", err)
	}
	if _, err := repo.ByID(ctx, "00000000-0000-4000-8000-000000000000"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("repo missing id: %v", err)
	}
}

func TestDuplicateSlug(t *testing.T) {
	ctx, _, repo := newRepo(t)
	if _, err := repo.Create(ctx, content.Content{Title: "a", Slug: "same", Status: content.StatusDraft}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, content.Content{Title: "b", Slug: "same", Status: content.StatusPublished}); !errors.Is(err, content.ErrSlugExists) {
		t.Fatalf("repo duplicate: %v", err)
	}
	_, err := content.NewService(repo).Create(ctx, content.CreateInput{Title: "c", Slug: "same"})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.Conflict {
		t.Fatalf("service duplicate: %v", err)
	}
	// The failed insert must not leave a row behind.
	if res, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: content.OrderAsc}); err != nil || res.Total != 1 {
		t.Fatalf("rows after conflict: %+v %v", res, err)
	}
}

func TestDatabaseConstraints(t *testing.T) {
	ctx, pool, _ := newRepo(t)
	for name, sql := range map[string]string{
		"status":      `INSERT INTO contents (title, slug, status) VALUES ('t', 'a', 'bogus')`,
		"blank title": `INSERT INTO contents (title, slug) VALUES ('   ', 'b')`,
		"long title":  `INSERT INTO contents (title, slug) VALUES (repeat('x', 256), 'c')`,
		"bad slug":    `INSERT INTO contents (title, slug) VALUES ('t', 'Bad Slug')`,
		"empty slug":  `INSERT INTO contents (title, slug) VALUES ('t', '')`,
	} {
		if _, err := pool.Exec(ctx, sql); err == nil {
			t.Errorf("%s accepted by the database", name)
		}
	}
}

func TestListEmptyAndBeyondLastPage(t *testing.T) {
	ctx, _, repo := newRepo(t)
	service := content.NewService(repo)
	params := content.ListParams{Page: 1, PerPage: 20, Sort: content.SortCreatedAt, Order: content.OrderDesc}
	res, err := service.List(ctx, params)
	if err != nil || res.Items == nil || len(res.Items) != 0 || res.Total != 0 || res.TotalPages != 0 || res.Page != 1 || res.PerPage != 20 {
		t.Fatalf("empty: %+v %v", res, err)
	}
	for i := range 5 {
		if _, err := service.Create(ctx, content.CreateInput{Title: fmt.Sprint("t", i), Slug: fmt.Sprint("s", i)}); err != nil {
			t.Fatal(err)
		}
	}
	params.PerPage = 2
	for page, want := range map[int]int{1: 2, 2: 2, 3: 1, 4: 0, 1000: 0} {
		params.Page = page
		res, err = service.List(ctx, params)
		if err != nil || len(res.Items) != want || res.Items == nil || res.Total != 5 || res.TotalPages != 3 || res.Page != page {
			t.Fatalf("page %d: %+v %v", page, res, err)
		}
	}
	params.Page = content.MaxPage
	if res, err = service.List(ctx, params); err != nil || len(res.Items) != 0 || res.Total != 5 {
		t.Fatalf("max page: %+v %v", res, err)
	}
}

type row struct {
	id, title string
	status    content.Status
	created   time.Time
	updated   time.Time
}

// seedTies creates rows whose sort values collide inside and across groups.
func seedTies(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repo *Repository) []row {
	t.Helper()
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	spec := []struct {
		title   string
		status  content.Status
		created int // hours after base; equal values collide
		updated int
	}{
		{"alpha", content.StatusDraft, 0, 5}, {"alpha", content.StatusPublished, 0, 5}, {"alpha", content.StatusDraft, 0, 7},
		{"beta", content.StatusDraft, 1, 5}, {"beta", content.StatusPublished, 1, 5}, {"beta", content.StatusPublished, 2, 7},
		{"gamma", content.StatusDraft, 2, 7}, {"gamma", content.StatusPublished, 2, 5}, {"gamma", content.StatusDraft, 3, 5},
		{"delta", content.StatusPublished, 3, 9}, {"delta", content.StatusDraft, 3, 9},
	}
	for i, s := range spec {
		c, err := repo.Create(ctx, content.Content{Title: s.title, Slug: fmt.Sprint("slug-", i), Status: s.status})
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `UPDATE contents SET created_at = $2, updated_at = $3 WHERE id = $1`,
			c.ID, base.Add(time.Duration(s.created)*time.Hour), base.Add(time.Duration(s.updated)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, err := pool.Query(ctx, `SELECT id::text, title, status, created_at, updated_at FROM contents`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []row
	for rows.Next() {
		var r row
		var status string
		if err := rows.Scan(&r.id, &r.title, &status, &r.created, &r.updated); err != nil {
			t.Fatal(err)
		}
		r.status = content.Status(status)
		all = append(all, r)
	}
	return all
}

// expectedOrder sorts by the field then id, both in the requested direction.
func expectedOrder(all []row, sortField, order string, status content.Status) []string {
	var picked []row
	for _, r := range all {
		if status == "" || r.status == status {
			picked = append(picked, r)
		}
	}
	key := func(r row) string {
		switch sortField {
		case content.SortTitle:
			return r.title
		case content.SortUpdatedAt:
			return r.updated.UTC().Format(time.RFC3339Nano)
		default:
			return r.created.UTC().Format(time.RFC3339Nano)
		}
	}
	slices.SortFunc(picked, func(a, b row) int {
		c := strings.Compare(key(a), key(b))
		if c == 0 {
			c = strings.Compare(a.id, b.id)
		}
		if order == content.OrderDesc {
			c = -c
		}
		return c
	})
	ids := make([]string, len(picked))
	for i, r := range picked {
		ids[i] = r.id
	}
	return ids
}

func TestListOrderingPagingAndFilter(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	all := seedTies(t, ctx, pool, repo)
	service := content.NewService(repo)
	for _, status := range []content.Status{"", content.StatusDraft, content.StatusPublished} {
		for _, sortField := range []string{content.SortCreatedAt, content.SortUpdatedAt, content.SortTitle} {
			for _, order := range []string{content.OrderAsc, content.OrderDesc} {
				for _, perPage := range []int{1, 2, 3, 100} {
					name := fmt.Sprintf("status=%q sort=%s order=%s per_page=%d", status, sortField, order, perPage)
					want := expectedOrder(all, sortField, order, status)
					var got []string
					seen := map[string]bool{}
					for page := 1; ; page++ {
						res, err := service.List(ctx, content.ListParams{Page: page, PerPage: perPage, Sort: sortField, Order: order, Status: status})
						if err != nil {
							t.Fatalf("%s page %d: %v", name, page, err)
						}
						if res.Total != len(want) || res.TotalPages != (len(want)+perPage-1)/perPage {
							t.Fatalf("%s page %d: total %d pages %d", name, page, res.Total, res.TotalPages)
						}
						if len(res.Items) == 0 {
							if page <= res.TotalPages {
								t.Fatalf("%s: page %d empty before the last page", name, page)
							}
							break
						}
						for _, item := range res.Items {
							if seen[item.ID] {
								t.Fatalf("%s: %s repeated on page %d", name, item.ID, page)
							}
							if status != "" && item.Status != status {
								t.Fatalf("%s: filter leaked %s", name, item.Status)
							}
							seen[item.ID] = true
							got = append(got, item.ID)
						}
					}
					if !slices.Equal(got, want) {
						t.Fatalf("%s:\n got %v\nwant %v", name, got, want)
					}
				}
			}
		}
	}
}

func TestSQLInjectionStrings(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)
	evil := "x'); DROP TABLE contents; --"
	created, err := service.Create(ctx, content.CreateInput{Title: evil, Slug: "evil", Body: evil})
	if err != nil {
		t.Fatal(err)
	}
	// Body is sanitized HTML, so the quote is stored entity-escaped; the text is otherwise intact.
	evilBody := "x&#39;); DROP TABLE contents; --"
	if got, err := service.Get(ctx, created.ID); err != nil || got.Title != evil || got.Body != evilBody {
		t.Fatalf("stored value changed: %+v %v", got, err)
	}
	var appErr *apperror.Error
	for _, params := range []content.ListParams{
		{Page: 1, PerPage: 10, Sort: "title;DROP TABLE contents", Order: content.OrderAsc},
		{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: "asc;DROP TABLE contents"},
		{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: content.OrderAsc, Status: "draft'; DROP TABLE contents; --"},
	} {
		if _, err := service.List(ctx, params); !errors.As(err, &appErr) || appErr.Kind != apperror.Validation {
			t.Fatalf("%+v: %v", params, err)
		}
	}
	// The repository itself also refuses anything outside its allowlist.
	if _, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 10, Sort: "title;DROP TABLE contents", Order: "asc"}); err == nil {
		t.Fatal("repository accepted an unlisted sort")
	}
	// A bad status value is only ever bound as data, so it matches nothing.
	res, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: content.OrderAsc, Status: "x' OR '1'='1"})
	if err != nil || res.Total != 0 || len(res.Items) != 0 {
		t.Fatalf("status bound as data: %+v %v", res, err)
	}
	if !tableExists(t, ctx, pool) {
		t.Fatal("contents table was dropped")
	}
	if res, err := repo.List(ctx, content.ListParams{Page: 1, PerPage: 10, Sort: content.SortTitle, Order: content.OrderAsc}); err != nil || res.Total != 1 {
		t.Fatalf("row lost: %+v %v", res, err)
	}
}

// stored is a row read straight from SQL, soft-deleted or not.
type stored struct {
	content.Content
	deletedAt *time.Time
}

func rawRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) stored {
	t.Helper()
	var r stored
	var status string
	err := pool.QueryRow(ctx, `SELECT id::text, title, slug, body, status, created_at, updated_at, scheduled_at, published_at, deleted_at FROM contents WHERE id = $1`, id).
		Scan(&r.ID, &r.Title, &r.Slug, &r.Body, &status, &r.CreatedAt, &r.UpdatedAt, &r.ScheduledAt, &r.PublishedAt, &r.deletedAt)
	if err != nil {
		t.Fatalf("row %s: %v", id, err)
	}
	r.Status = content.Status(status)
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	for _, at := range []**time.Time{&r.ScheduledAt, &r.PublishedAt} {
		if *at != nil {
			utc := (**at).UTC()
			*at = &utc
		}
	}
	return r
}

// sameContent reports whether two entries are identical in every field. The
// lifecycle fields are pointers, so they are compared by value; the other
// fields are compared exactly as the struct comparison did before.
func sameContent(a, b content.Content) bool {
	if !lcTimeEq(a.ScheduledAt, b.ScheduledAt) || !lcTimeEq(a.PublishedAt, b.PublishedAt) {
		return false
	}
	a.ScheduledAt, a.PublishedAt, b.ScheduledAt, b.PublishedAt = nil, nil, nil, nil
	return a == b
}

// seedPast creates an entry and backdates both timestamps, so that a later
// now() is strictly greater and "unchanged" is a meaningful assertion.
func seedPast(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repo *Repository, slug string, status content.Status) content.Content {
	t.Helper()
	c, err := repo.Create(ctx, content.Content{Title: "Title " + slug, Slug: slug, Body: "body " + slug, Status: status})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)
	if _, err := pool.Exec(ctx, `UPDATE contents SET created_at = $2, updated_at = $3 WHERE id = $1`, c.ID, past, past.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return rawRow(t, ctx, pool, c.ID).Content
}

func str(s string) *string { return &s }

func TestUpdatePartialAndTimestamps(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)
	for name, tc := range map[string]struct {
		in   content.UpdateInput
		want func(*content.Content)
	}{
		"title":      {content.UpdateInput{Title: str("  New title ")}, func(c *content.Content) { c.Title = "New title" }},
		"slug":       {content.UpdateInput{Slug: str("new-slug")}, func(c *content.Content) { c.Slug = "new-slug" }},
		"body":       {content.UpdateInput{Body: str("new\nbody ✓")}, func(c *content.Content) { c.Body = "new\nbody ✓" }},
		"empty body": {content.UpdateInput{Body: str("")}, func(c *content.Content) { c.Body = "" }},
		"status":     {content.UpdateInput{Status: str("draft")}, func(c *content.Content) {}},
		"all":        {content.UpdateInput{Title: str("T"), Slug: str("s"), Body: str("b"), Status: str("draft")}, func(c *content.Content) { c.Title, c.Slug, c.Body = "T", "s", "b" }},
	} {
		t.Run(name, func(t *testing.T) {
			before := seedPast(t, ctx, pool, repo, "p-"+strings.ReplaceAll(name, " ", "-"), content.StatusDraft)
			got, err := service.Update(ctx, strings.ToUpper(before.ID), tc.in)
			if err != nil {
				t.Fatal(err)
			}
			want := before
			tc.want(&want)
			if got.ID != before.ID || got.Title != want.Title || got.Slug != want.Slug || got.Body != want.Body || got.Status != want.Status {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if !got.CreatedAt.Equal(before.CreatedAt) {
				t.Fatalf("created_at changed: %v -> %v", before.CreatedAt, got.CreatedAt)
			}
			if !got.UpdatedAt.After(before.UpdatedAt) || got.UpdatedAt.After(time.Now().Add(time.Minute)) || got.UpdatedAt.Location() != time.UTC {
				t.Fatalf("updated_at not advanced to now: %v -> %v", before.UpdatedAt, got.UpdatedAt)
			}
			row := rawRow(t, ctx, pool, before.ID)
			if !sameContent(row.Content, got) || row.deletedAt != nil {
				t.Fatalf("stored %+v (deleted_at %v), returned %+v", row.Content, row.deletedAt, got)
			}
		})
	}
}

func TestUpdateNotFound(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	if _, err := repo.Update(ctx, "00000000-0000-4000-8000-000000000000", content.UpdateParams{Title: str("x")}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	c := seedPast(t, ctx, pool, repo, "gone", content.StatusDraft)
	if err := repo.Delete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, c.ID, content.UpdateParams{Title: str("x")}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("soft-deleted: %v", err)
	}
	_, err := content.NewService(repo).Update(ctx, c.ID, content.UpdateInput{Title: str("x")})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.NotFound {
		t.Fatalf("service soft-deleted: %v", err)
	}
	// A failed update must not revive or change the deleted row.
	row := rawRow(t, ctx, pool, c.ID)
	if row.Title != c.Title || row.deletedAt == nil || !row.UpdatedAt.Equal(c.UpdatedAt) {
		t.Fatalf("soft-deleted row modified: %+v deleted_at=%v", row.Content, row.deletedAt)
	}
}

func TestUpdateSlugConflict(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	a := seedPast(t, ctx, pool, repo, "slug-a", content.StatusDraft)
	b := seedPast(t, ctx, pool, repo, "slug-b", content.StatusDraft)
	gone := seedPast(t, ctx, pool, repo, "slug-gone", content.StatusDraft)
	if err := repo.Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	service := content.NewService(repo)
	for name, slug := range map[string]string{"another live row": b.Slug, "a soft-deleted row": gone.Slug} {
		_, err := service.Update(ctx, a.ID, content.UpdateInput{Title: str("changed"), Slug: str(slug)})
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperror.Conflict || !errors.Is(err, content.ErrSlugExists) {
			t.Fatalf("slug of %s: %v", name, err)
		}
		// A rejected PATCH leaves the whole row untouched, updated_at included.
		if row := rawRow(t, ctx, pool, a.ID); !sameContent(row.Content, a) {
			t.Fatalf("rejected PATCH changed the row: %+v want %+v", row.Content, a)
		}
	}
	// The row's own slug is not a violation.
	got, err := service.Update(ctx, a.ID, content.UpdateInput{Slug: str(a.Slug)})
	if err != nil || got.Slug != a.Slug || !got.UpdatedAt.After(a.UpdatedAt) {
		t.Fatalf("own slug: %+v %v", got, err)
	}
}

func TestDeleteIsSoft(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	c := seedPast(t, ctx, pool, repo, "to-delete", content.StatusPublished)
	other := seedPast(t, ctx, pool, repo, "survivor", content.StatusPublished)
	service := content.NewService(repo)
	before := time.Now().Add(-time.Minute)
	if err := service.Delete(ctx, strings.ToUpper(c.ID)); err != nil {
		t.Fatal(err)
	}
	row := rawRow(t, ctx, pool, c.ID) // the row must still exist
	if row.deletedAt == nil || row.deletedAt.Before(before) || row.deletedAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("deleted_at = %v", row.deletedAt)
	}
	if !sameContent(row.Content, c) {
		t.Fatalf("delete changed more than deleted_at: %+v want %+v", row.Content, c)
	}
	if !row.CreatedAt.Equal(c.CreatedAt) || !row.UpdatedAt.Equal(c.UpdatedAt) {
		t.Fatalf("timestamps changed: %v %v", row.CreatedAt, row.UpdatedAt)
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents`).Scan(&total); err != nil || total != 2 {
		t.Fatalf("physical rows = %d (%v)", total, err)
	}
	if o := rawRow(t, ctx, pool, other.ID); o.deletedAt != nil || !sameContent(o.Content, other) {
		t.Fatalf("other row touched: %+v", o)
	}
	// Second delete and unknown id.
	first := *row.deletedAt
	err := service.Delete(ctx, c.ID)
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.NotFound || !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if again := rawRow(t, ctx, pool, c.ID); !again.deletedAt.Equal(first) {
		t.Fatalf("second delete moved deleted_at: %v -> %v", first, again.deletedAt)
	}
	if err := repo.Delete(ctx, "00000000-0000-4000-8000-000000000000"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestSoftDeletedRowsAreExcludedFromReads(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)
	var deletedDraft, deletedPublished content.Content
	for i := range 7 {
		status := content.StatusDraft
		if i%2 == 1 {
			status = content.StatusPublished
		}
		c := seedPast(t, ctx, pool, repo, fmt.Sprint("r", i), status)
		switch i {
		case 2:
			deletedDraft = c
		case 3:
			deletedPublished = c
		}
	}
	// 7 rows: draft r0 r2 r4 r6, published r1 r3 r5. Delete r2 (draft) and r3 (published).
	for _, c := range []content.Content{deletedDraft, deletedPublished} {
		if err := repo.Delete(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []content.Content{deletedDraft, deletedPublished} {
		if _, err := repo.ByID(ctx, c.ID); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("ByID of deleted %s: %v", c.Slug, err)
		}
		if _, err := service.Get(ctx, c.ID); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("Get of deleted %s: %v", c.Slug, err)
		}
	}
	for _, tc := range []struct {
		status     content.Status
		perPage    int
		total      int
		totalPages int
	}{
		{"", 100, 5, 1}, {"", 2, 5, 3}, {"", 5, 5, 1},
		{content.StatusDraft, 100, 3, 1}, {content.StatusDraft, 2, 3, 2},
		{content.StatusPublished, 100, 2, 1}, {content.StatusPublished, 1, 2, 2},
	} {
		name := fmt.Sprintf("status=%q per_page=%d", tc.status, tc.perPage)
		seen := 0
		for page := 1; page <= tc.totalPages+1; page++ {
			res, err := service.List(ctx, content.ListParams{Page: page, PerPage: tc.perPage, Sort: content.SortCreatedAt, Order: content.OrderAsc, Status: tc.status})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if res.Total != tc.total || res.TotalPages != tc.totalPages {
				t.Fatalf("%s page %d: total %d pages %d, want %d/%d", name, page, res.Total, res.TotalPages, tc.total, tc.totalPages)
			}
			for _, item := range res.Items {
				if item.ID == deletedDraft.ID || item.ID == deletedPublished.ID {
					t.Fatalf("%s: deleted %s listed", name, item.Slug)
				}
				seen++
			}
		}
		if seen != tc.total {
			t.Fatalf("%s: listed %d items, want %d", name, seen, tc.total)
		}
	}
}

func TestCreateWithSoftDeletedSlugConflicts(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	c := seedPast(t, ctx, pool, repo, "reserved", content.StatusDraft)
	if err := repo.Delete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, content.Content{Title: "again", Slug: "reserved", Status: content.StatusDraft}); !errors.Is(err, content.ErrSlugExists) {
		t.Fatalf("repo: %v", err)
	}
	_, err := content.NewService(repo).Create(ctx, content.CreateInput{Title: "again", Slug: "reserved"})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.Conflict {
		t.Fatalf("service: %v", err)
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents`).Scan(&total); err != nil || total != 1 {
		t.Fatalf("rows after conflict = %d (%v)", total, err)
	}
}

// TestSoftDeleteMigrationUpDown applies the v1 migration alone, adds data, then
// runs the soft-delete migration Up and Down in the random test schema.
func TestSoftDeleteMigrationUpDown(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	if _, err := pool.Exec(ctx, migrationSQL(t, migrationPath, "up")); err != nil {
		t.Fatalf("v1 Up failed: %v", err)
	}
	past := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i, slug := range []string{"keep-a", "keep-b"} {
		if _, err := pool.Exec(ctx, `INSERT INTO contents (title, slug, body, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			"Title "+slug, slug, "body "+slug, []string{"draft", "published"}[i], past.Add(time.Duration(i)*time.Hour), past.Add(time.Duration(i+5)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func() []content.Content {
		rows, err := pool.Query(ctx, `SELECT id::text, title, slug, body, status, created_at, updated_at FROM contents ORDER BY slug`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []content.Content
		for rows.Next() {
			c, err := scan(rows)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, c)
		}
		return out
	}
	columnTypes := func() map[string]string {
		rows, err := pool.Query(ctx, `SELECT column_name, data_type || ' ' || is_nullable FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'contents'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var name, typ string
			if err := rows.Scan(&name, &typ); err != nil {
				t.Fatal(err)
			}
			out[name] = typ
		}
		return out
	}
	v1 := snapshot()
	if len(v1) != 2 || len(columnTypes()) != 7 {
		t.Fatalf("v1 state: %d rows, %v", len(v1), columnTypes())
	}

	if _, err := pool.Exec(ctx, migrationSQL(t, softDeleteMigrationPath, "up")); err != nil {
		t.Fatalf("soft-delete Up failed: %v", err)
	}
	if cols := columnTypes(); len(cols) != 8 || cols["deleted_at"] != "timestamp with time zone YES" {
		t.Fatalf("columns after Up: %v", cols)
	}
	if after := snapshot(); !slices.Equal(after, v1) {
		t.Fatalf("Up changed existing data:\n got %+v\nwant %+v", after, v1)
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE deleted_at IS NULL`).Scan(&live); err != nil || live != 2 {
		t.Fatalf("rows with deleted_at NULL = %d (%v)", live, err)
	}
	var unique int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'contents_slug_key' AND contype = 'u' AND conrelid = to_regclass('contents')`).Scan(&unique)
	if err != nil || unique != 1 {
		t.Fatalf("contents_slug_key changed (%d, %v)", unique, err)
	}

	// This historical schema predates lifecycle/retry columns required by the
	// current repository. Exercise its tombstone directly, keeping the migration
	// Up/Down column-count assertions specific to the soft-delete migration.
	if _, err := pool.Exec(ctx, `UPDATE contents SET deleted_at=now() WHERE id=$1`, v1[0].ID); err != nil {
		t.Fatal(err)
	}
	// Read live-row visibility with plain SQL for the same reason.
	var visible int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE id = $1 AND deleted_at IS NULL`, v1[0].ID).Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("deleted row visible: %d (%v)", visible, err)
	}

	if _, err := pool.Exec(ctx, migrationSQL(t, softDeleteMigrationPath, "down")); err != nil {
		t.Fatalf("soft-delete Down failed: %v", err)
	}
	if cols := columnTypes(); len(cols) != 7 || cols["deleted_at"] != "" {
		t.Fatalf("columns after Down: %v", cols)
	}
	// v1 columns are intact; the soft-deleted row is back because the state is lost.
	if after := snapshot(); !slices.Equal(after, v1) {
		t.Fatalf("Down changed v1 data:\n got %+v\nwant %+v", after, v1)
	}
	// Up works again and every row is live.
	if _, err := pool.Exec(ctx, migrationSQL(t, softDeleteMigrationPath, "up")); err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE deleted_at IS NULL`).Scan(&live); err != nil || live != 2 {
		t.Fatalf("rows with deleted_at NULL after second Up = %d (%v)", live, err)
	}
}
