package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
)

const taxonomyMigrationPath = "../../../../migrations/20261118000100_taxonomy.sql"

// filterRow is one seeded content entry with its links, the model the
// expectations are computed from.
type filterRow struct {
	id, title string
	status    content.Status
	created   time.Time
	updated   time.Time
	cats      []string
	tags      []string
	deleted   bool
}

type filterFixture struct {
	rows               []filterRow
	root, child, other string // category ids; child is a child of root
	tagOne, tagTwo     string
	unknown            string
}

func scalar(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(ctx, sql, args...).Scan(&out); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return out
}

// seedFilterFixture applies the taxonomy migration to the test schema and
// seeds taxonomy rows with raw SQL: this package never imports taxonomy.
//
//	root > child, other (separate root), tags one and two
//	c1 draft      cats{root}        tags{one}
//	c2 published  cats{root}        tags{one, two}
//	c3 published  cats{child}       tags{}
//	c4 published  cats{root, other} tags{two}
//	c5 draft      cats{root}        tags{one}   soft-deleted
//	c6 published  cats{}            tags{}
//	c7 draft      cats{child}       tags{one}
func seedFilterFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repo *Repository) filterFixture {
	t.Helper()
	if _, err := pool.Exec(ctx, migrationSQL(t, taxonomyMigrationPath, "up")); err != nil {
		t.Fatalf("taxonomy migration Up failed: %v", err)
	}
	var f filterFixture
	f.root = scalar(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('Root', 'root') RETURNING id::text`)
	f.child = scalar(t, ctx, pool, `INSERT INTO categories (name, slug, parent_id) VALUES ('Child', 'child', $1) RETURNING id::text`, f.root)
	f.other = scalar(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('Other', 'other') RETURNING id::text`)
	f.tagOne = scalar(t, ctx, pool, `INSERT INTO tags (name, slug) VALUES ('One', 'one') RETURNING id::text`)
	f.tagTwo = scalar(t, ctx, pool, `INSERT INTO tags (name, slug) VALUES ('Two', 'two') RETURNING id::text`)
	f.unknown = "00000000-0000-4000-8000-00000000dead"

	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	spec := []struct {
		title   string
		status  content.Status
		created int // hours after base; equal values collide
		updated int
		cats    []string
		tags    []string
		deleted bool
	}{
		{"alpha", content.StatusDraft, 0, 5, []string{f.root}, []string{f.tagOne}, false},
		{"alpha", content.StatusPublished, 1, 5, []string{f.root}, []string{f.tagOne, f.tagTwo}, false},
		{"beta", content.StatusPublished, 1, 7, []string{f.child}, nil, false},
		{"beta", content.StatusPublished, 2, 7, []string{f.root, f.other}, []string{f.tagTwo}, false},
		{"gamma", content.StatusDraft, 2, 9, []string{f.root}, []string{f.tagOne}, true},
		{"gamma", content.StatusPublished, 3, 9, nil, nil, false},
		{"delta", content.StatusDraft, 3, 5, []string{f.child}, []string{f.tagOne}, false},
	}
	for i, s := range spec {
		c, err := repo.Create(ctx, content.Content{Title: s.title, Slug: fmt.Sprint("slug-", i), Status: s.status})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE contents SET created_at = $2, updated_at = $3 WHERE id = $1`,
			c.ID, base.Add(time.Duration(s.created)*time.Hour), base.Add(time.Duration(s.updated)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		for _, id := range s.cats {
			if _, err := pool.Exec(ctx, `INSERT INTO content_categories (content_id, category_id) VALUES ($1, $2)`, c.ID, id); err != nil {
				t.Fatal(err)
			}
		}
		for _, id := range s.tags {
			if _, err := pool.Exec(ctx, `INSERT INTO content_tags (content_id, tag_id) VALUES ($1, $2)`, c.ID, id); err != nil {
				t.Fatal(err)
			}
		}
		if s.deleted {
			if _, err := pool.Exec(ctx, `UPDATE contents SET deleted_at = now() WHERE id = $1`, c.ID); err != nil {
				t.Fatal(err)
			}
		}
		f.rows = append(f.rows, filterRow{
			id: c.ID, title: s.title, status: s.status, cats: s.cats, tags: s.tags, deleted: s.deleted,
			created: base.Add(time.Duration(s.created) * time.Hour), updated: base.Add(time.Duration(s.updated) * time.Hour),
		})
	}
	return f
}

// expect returns the ids the filter must return, in order: live rows only,
// linked directly to the category and the tag when given, sorted by the field
// and then id, both in the requested direction.
func (f filterFixture) expect(category, tag, sortField, order string, status content.Status) []string {
	var picked []filterRow
	for _, r := range f.rows {
		switch {
		case r.deleted,
			status != "" && r.status != status,
			category != "" && !slices.Contains(r.cats, category),
			tag != "" && !slices.Contains(r.tags, tag):
			continue
		}
		picked = append(picked, r)
	}
	slices.SortFunc(picked, func(a, b filterRow) int {
		var c int
		switch sortField {
		case content.SortCreatedAt:
			c = a.created.Compare(b.created)
		case content.SortUpdatedAt:
			c = a.updated.Compare(b.updated)
		default:
			c = cmp.Compare(a.title, b.title)
		}
		if c == 0 {
			c = cmp.Compare(a.id, b.id)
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

func (f filterFixture) idsOf(titleSlugIdx ...int) []string {
	var out []string
	for _, i := range titleSlugIdx {
		out = append(out, f.rows[i].id)
	}
	slices.Sort(out)
	return out
}

func listIDs(t *testing.T, ctx context.Context, service *content.Service, p content.ListParams) ([]string, content.ListResult) {
	t.Helper()
	res, err := service.List(ctx, p)
	if err != nil {
		t.Fatalf("%+v: %v", p, err)
	}
	if res.Items == nil {
		t.Fatalf("%+v: items is nil", p)
	}
	ids := make([]string, len(res.Items))
	for i, item := range res.Items {
		ids[i] = item.ID
	}
	return ids, res
}

// TestListLinkFilters runs on a real PostgreSQL schema: the filters match only
// direct links (a content linked to a child category is not found under its
// parent), AND together, count and page the same way, and never show
// soft-deleted entries.
func TestListLinkFilters(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{migrationPath, softDeleteMigrationPath, lifecycleMigrationPath, "../../../../migrations/20261120000100_media.sql", "../../../../migrations/20261123000100_content_publish_retry.sql"} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatal("migration Up failed (details hidden)")
		}
	}
	repo := New(pool)
	f := seedFilterFixture(t, ctx, pool, repo)
	service := content.NewService(repo)
	params := func(category, tag string) content.ListParams {
		return content.ListParams{Page: 1, PerPage: 100, Sort: content.SortTitle, Order: content.OrderAsc, CategoryID: category, TagID: tag}
	}
	sorted := func(ids []string) []string { out := slices.Clone(ids); slices.Sort(out); return out }

	// Direct links only: c3 and c7 are under child, not under root.
	for name, tc := range map[string]struct {
		category, tag string
		want          []string
	}{
		"root":              {f.root, "", f.idsOf(0, 1, 3)},
		"child":             {f.child, "", f.idsOf(2, 6)},
		"other":             {f.other, "", f.idsOf(3)},
		"tag one":           {"", f.tagOne, f.idsOf(0, 1, 6)},
		"tag two":           {"", f.tagTwo, f.idsOf(1, 3)},
		"root and tag one":  {f.root, f.tagOne, f.idsOf(0, 1)},
		"root and tag two":  {f.root, f.tagTwo, f.idsOf(1, 3)},
		"child and tag two": {f.child, f.tagTwo, nil},
		"other and tag one": {f.other, f.tagOne, nil},
		"unknown category":  {f.unknown, "", nil},
		"unknown tag":       {"", f.unknown, nil},
		"unknown both":      {f.unknown, f.unknown, nil},
		"known and unknown": {f.root, f.unknown, nil},
		"upper-case ids":    {strings.ToUpper(f.root), strings.ToUpper(f.tagOne), f.idsOf(0, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			got, res := listIDs(t, ctx, service, params(tc.category, tc.tag))
			if !slices.Equal(sorted(got), sorted(tc.want)) || res.Total != len(tc.want) {
				t.Fatalf("got %v total %d, want %v", got, res.Total, tc.want)
			}
			if len(tc.want) == 0 && (res.TotalPages != 0 || res.Total != 0) {
				t.Fatalf("empty result: %+v", res)
			}
		})
	}

	// The soft-deleted row is linked to root and tag one but never listed.
	for _, p := range []content.ListParams{params(f.root, ""), params("", f.tagOne), params(f.root, f.tagOne), params("", "")} {
		got, _ := listIDs(t, ctx, service, p)
		if slices.Contains(got, f.rows[4].id) {
			t.Fatalf("soft-deleted entry listed for %+v", p)
		}
	}

	// total and total_pages follow the filter, and the pages add up.
	res, err := service.List(ctx, content.ListParams{Page: 2, PerPage: 2, Sort: content.SortCreatedAt, Order: content.OrderAsc, CategoryID: f.root})
	if err != nil || res.Total != 3 || res.TotalPages != 2 || len(res.Items) != 1 || res.Page != 2 || res.PerPage != 2 {
		t.Fatalf("paged root filter: %+v %v", res, err)
	}
	res, err = service.List(ctx, content.ListParams{Page: 3, PerPage: 2, Sort: content.SortCreatedAt, Order: content.OrderAsc, CategoryID: f.root})
	if err != nil || res.Total != 3 || res.TotalPages != 2 || len(res.Items) != 0 || res.Items == nil {
		t.Fatalf("beyond the last page: %+v %v", res, err)
	}

	// Without the new parameters the unfiltered list still has every live entry.
	if got, res := listIDs(t, ctx, service, params("", "")); len(got) != 6 || res.Total != 6 {
		t.Fatalf("unfiltered: %v total %d", got, res.Total)
	}
}

// TestListLinkFiltersCombineWithStatusSortOrderAndPaging checks every
// combination against the model, page by page.
func TestListLinkFiltersCombineWithStatusSortOrderAndPaging(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	for _, path := range []string{migrationPath, softDeleteMigrationPath, lifecycleMigrationPath, "../../../../migrations/20261120000100_media.sql", "../../../../migrations/20261123000100_content_publish_retry.sql"} {
		if _, err := pool.Exec(ctx, migrationSQL(t, path, "up")); err != nil {
			t.Fatal("migration Up failed (details hidden)")
		}
	}
	repo := New(pool)
	f := seedFilterFixture(t, ctx, pool, repo)
	service := content.NewService(repo)
	for _, category := range []string{"", f.root, f.child, f.other, f.unknown} {
		for _, tag := range []string{"", f.tagOne, f.tagTwo, f.unknown} {
			for _, status := range []content.Status{"", content.StatusDraft, content.StatusPublished} {
				for _, sortField := range []string{content.SortCreatedAt, content.SortUpdatedAt, content.SortTitle} {
					for _, order := range []string{content.OrderAsc, content.OrderDesc} {
						for _, perPage := range []int{2, 100} {
							name := fmt.Sprintf("category=%q tag=%q status=%q sort=%s order=%s per_page=%d", category, tag, status, sortField, order, perPage)
							want := f.expect(category, tag, sortField, order, status)
							var got []string
							for page := 1; ; page++ {
								ids, res := listIDs(t, ctx, service, content.ListParams{
									Page: page, PerPage: perPage, Sort: sortField, Order: order, Status: status,
									CategoryID: category, TagID: tag,
								})
								if res.Total != len(want) || res.TotalPages != (len(want)+perPage-1)/perPage {
									t.Fatalf("%s page %d: total %d pages %d, want total %d", name, page, res.Total, res.TotalPages, len(want))
								}
								if len(ids) == 0 {
									if page <= res.TotalPages {
										t.Fatalf("%s: page %d empty before the last page", name, page)
									}
									break
								}
								got = append(got, ids...)
							}
							if !slices.Equal(got, want) {
								t.Fatalf("%s:\n got %v\nwant %v", name, got, want)
							}
						}
					}
				}
			}
		}
	}
}
