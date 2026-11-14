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

const migrationPath = "../../../../migrations/20261114000100_content.sql"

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

// migrationSQL returns the Goose Up or Down section of the content migration.
func migrationSQL(t *testing.T, section string) string {
	t.Helper()
	raw, err := os.ReadFile(migrationPath)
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
	if _, err := pool.Exec(ctx, migrationSQL(t, "up")); err != nil {
		t.Fatal("migration Up failed (details hidden)")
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

func TestMigrationUpDown(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	if _, err := pool.Exec(ctx, migrationSQL(t, "up")); err != nil {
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
	if _, err := pool.Exec(ctx, migrationSQL(t, "down")); err != nil {
		t.Fatalf("migration Down failed: %v", err)
	}
	if tableExists(t, ctx, pool) {
		t.Fatal("contents survived Down")
	}
	// Up must work again after Down.
	if _, err := pool.Exec(ctx, migrationSQL(t, "up")); err != nil || !tableExists(t, ctx, pool) {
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
	published, err := service.Create(ctx, content.CreateInput{Title: "ü", Slug: "second", Body: "multi\nline ✓", Status: "published"})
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
		"status":      `INSERT INTO contents (title, slug, status) VALUES ('t', 'a', 'archived')`,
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
	if got, err := service.Get(ctx, created.ID); err != nil || got.Title != evil || got.Body != evil {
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
