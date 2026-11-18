package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/shared/apperror"
)

// These tests need the dedicated local golang_core_test (see newSchemaPool) and
// skip without it. Each works in its own random schema and applies Up only.

var (
	pubT1 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	pubT2 = time.Date(2026, 3, 2, 10, 0, 0, 123456000, time.UTC)
	pubT3 = time.Date(2026, 3, 3, 10, 0, 0, 0, time.UTC)
	// pubPast is a scheduled_at that has already passed.
	pubPast = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

// pubRow describes one seeded row. Zero published_at/scheduled_at stay NULL.
type pubRow struct {
	id, slug  string
	status    content.Status
	published *time.Time
	scheduled *time.Time
	deleted   bool
}

func pubID(n int) string {
	return strings.Replace("00000000-0000-4000-8000-00000000000N", "N", string(rune('0'+n)), 1)
}

func pubSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, r pubRow) {
	t.Helper()
	var deletedAt *time.Time
	if r.deleted {
		v := pubT3
		deletedAt = &v
	}
	_, err := pool.Exec(ctx, `INSERT INTO contents (id, title, slug, body, status, scheduled_at, published_at, deleted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		r.id, "Title "+r.slug, r.slug, "body "+r.slug, string(r.status), r.scheduled, r.published, deletedAt, pubT1)
	if err != nil {
		t.Fatalf("seed %s row %s: %v", r.status, r.slug, err)
	}
}

func pubPtr(v time.Time) *time.Time { return &v }

func pubIDs(items []content.Content) []string {
	ids := make([]string, len(items))
	for i, c := range items {
		ids[i] = c.ID
	}
	return ids
}

func pubNotFound(t *testing.T, err error, label string) {
	t.Helper()
	if !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("%s: error = %v, want ErrNotFound", label, err)
	}
}

// pubSeedAll seeds content in all four statuses, a soft-deleted published row
// and four published rows: 1 oldest, 2 and 3 with the same published_at, 4 newest.
func pubSeedAll(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, r := range []pubRow{
		{id: pubID(1), slug: "pub-old", status: content.StatusPublished, published: pubPtr(pubT1)},
		{id: pubID(2), slug: "pub-tie-low", status: content.StatusPublished, published: pubPtr(pubT2)},
		{id: pubID(3), slug: "pub-tie-high", status: content.StatusPublished, published: pubPtr(pubT2)},
		{id: pubID(4), slug: "pub-new", status: content.StatusPublished, published: pubPtr(pubT3)},
		{id: pubID(5), slug: "a-draft", status: content.StatusDraft},
		{id: pubID(6), slug: "a-scheduled-past", status: content.StatusScheduled, scheduled: pubPtr(pubPast)},
		{id: pubID(7), slug: "a-archived", status: content.StatusArchived},
		{id: pubID(8), slug: "a-published-deleted", status: content.StatusPublished, published: pubPtr(pubT3.Add(time.Hour)), deleted: true},
	} {
		pubSeed(t, ctx, pool, r)
	}
}

func TestIntegrationPublicListOnlyPublishedLiveInOrder(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeedAll(t, ctx, pool)

	got, err := repo.ListPublished(ctx, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	// published_at DESC, then id DESC for the equal published_at pair.
	want := []string{pubID(4), pubID(3), pubID(2), pubID(1)}
	if !slices.Equal(pubIDs(got.Items), want) || got.Total != 4 {
		t.Fatalf("ids %v total %d, want %v total 4", pubIDs(got.Items), got.Total, want)
	}
	for _, c := range got.Items {
		if c.Status != content.StatusPublished || c.PublishedAt == nil || c.PublishedAt.Location() != time.UTC ||
			c.Title == "" || c.Slug == "" || c.Body == "" || c.ID == "" {
			t.Fatalf("incomplete published item %+v", c)
		}
	}
	if !got.Items[2].PublishedAt.Equal(pubT2) {
		t.Fatalf("published_at = %v, want %v", got.Items[2].PublishedAt, pubT2)
	}
}

func TestIntegrationPublicListPagination(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeedAll(t, ctx, pool)
	for _, tc := range []struct {
		page, perPage int
		want          []string
	}{
		{1, 2, []string{pubID(4), pubID(3)}},
		{2, 2, []string{pubID(2), pubID(1)}},
		{3, 2, []string{}},
		{1, 3, []string{pubID(4), pubID(3), pubID(2)}},
		{2, 3, []string{pubID(1)}},
		{9999999, 100, []string{}},
	} {
		got, err := repo.ListPublished(ctx, tc.page, tc.perPage)
		if err != nil {
			t.Fatal(err)
		}
		if got.Items == nil || !slices.Equal(pubIDs(got.Items), tc.want) || got.Total != 4 {
			t.Fatalf("page %d per_page %d: ids %v (nil=%t) total %d, want %v total 4",
				tc.page, tc.perPage, pubIDs(got.Items), got.Items == nil, got.Total, tc.want)
		}
	}
}

func TestIntegrationPublicListEmpty(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeed(t, ctx, pool, pubRow{id: pubID(1), slug: "only-draft", status: content.StatusDraft})
	got, err := repo.ListPublished(ctx, 1, 20)
	if err != nil || got.Items == nil || len(got.Items) != 0 || got.Total != 0 {
		t.Fatalf("result %+v, err %v", got, err)
	}
}

func TestIntegrationPublicBySlugMatrix(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeedAll(t, ctx, pool)

	got, err := repo.PublishedBySlug(ctx, "pub-new")
	if err != nil || got.ID != pubID(4) || got.Status != content.StatusPublished || got.PublishedAt == nil || !got.PublishedAt.Equal(pubT3) {
		t.Fatalf("published slug: %+v, %v", got, err)
	}
	for _, slug := range []string{
		"a-draft", "a-scheduled-past", "a-archived", "a-published-deleted", "no-such-slug",
		"", "PUB-NEW", "pub-new ", "pub_new", strings.Repeat("a", 300),
	} {
		_, err := repo.PublishedBySlug(ctx, slug)
		pubNotFound(t, err, "slug "+slug[:min(len(slug), 20)])
	}
}

func TestIntegrationPublicServiceNotFoundMatrix(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeedAll(t, ctx, pool)
	service := content.NewPublicService(repo)

	if got, err := service.GetBySlug(ctx, "pub-old"); err != nil || got.ID != pubID(1) {
		t.Fatalf("published: %+v, %v", got, err)
	}
	var first *apperror.Error
	for _, slug := range []string{"a-draft", "a-scheduled-past", "a-archived", "a-published-deleted", "no-such-slug", "Bad_Slug", strings.Repeat("a", 256)} {
		_, err := service.GetBySlug(ctx, slug)
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperror.NotFound || len(appErr.Fields) != 0 {
			t.Fatalf("slug %.20s: %v", slug, err)
		}
		if first == nil {
			first = appErr
		} else if appErr.PublicMessage != first.PublicMessage {
			t.Fatalf("slug %.20s: message differs", slug)
		}
	}
}

// A scheduled row whose scheduled_at has passed stays invisible until the
// worker publishes it: visibility never derives from scheduled_at.
func TestIntegrationPublicScheduledVisibleOnlyAfterPublishDue(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	pubSeed(t, ctx, pool, pubRow{id: pubID(1), slug: "due-entry", status: content.StatusScheduled, scheduled: pubPtr(pubPast)})

	if got, err := repo.ListPublished(ctx, 1, 20); err != nil || got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("before PublishDue: %+v, %v", got, err)
	}
	_, err := repo.PublishedBySlug(ctx, "due-entry")
	pubNotFound(t, err, "before PublishDue")

	if n, err := repo.PublishDue(ctx, 50); err != nil || n != 1 {
		t.Fatalf("PublishDue = %d, %v", n, err)
	}
	got, err := repo.ListPublished(ctx, 1, 20)
	if err != nil || got.Total != 1 || len(got.Items) != 1 || got.Items[0].ID != pubID(1) || got.Items[0].PublishedAt == nil {
		t.Fatalf("after PublishDue: %+v, %v", got, err)
	}
	if one, err := repo.PublishedBySlug(ctx, "due-entry"); err != nil || one.ID != pubID(1) {
		t.Fatalf("detail after PublishDue: %+v, %v", one, err)
	}
}

func TestIntegrationPublicUnpublishArchiveDeleteDisappearImmediately(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	for i, slug := range []string{"keep-me", "to-unpublish", "to-archive", "to-delete"} {
		pubSeed(t, ctx, pool, pubRow{id: pubID(i + 1), slug: slug, status: content.StatusPublished, published: pubPtr(pubT1.Add(time.Duration(i) * time.Hour))})
	}
	visible := func() []string {
		t.Helper()
		got, err := repo.ListPublished(ctx, 1, 20)
		if err != nil {
			t.Fatal(err)
		}
		return pubIDs(got.Items)
	}
	if got := visible(); len(got) != 4 {
		t.Fatalf("setup: %v", got)
	}

	steps := []struct {
		slug  string
		apply func() error
		left  int
	}{
		{"to-unpublish", func() error { _, err := repo.Unpublish(ctx, pubID(2)); return err }, 3},
		{"to-archive", func() error { _, err := repo.Archive(ctx, pubID(3)); return err }, 2},
		{"to-delete", func() error { return repo.Delete(ctx, pubID(4)) }, 1},
	}
	for _, s := range steps {
		if err := s.apply(); err != nil {
			t.Fatalf("%s: %v", s.slug, err)
		}
		if got := visible(); len(got) != s.left {
			t.Fatalf("after %s the list has %v", s.slug, got)
		}
		_, err := repo.PublishedBySlug(ctx, s.slug)
		pubNotFound(t, err, "detail after "+s.slug)
	}
	if got := visible(); !slices.Equal(got, []string{pubID(1)}) {
		t.Fatalf("remaining: %v", got)
	}
	if _, err := repo.PublishedBySlug(ctx, "keep-me"); err != nil {
		t.Fatalf("untouched entry vanished: %v", err)
	}

	// Publishing the unpublished draft makes it visible again at once.
	if _, err := repo.Publish(ctx, pubID(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.PublishedBySlug(ctx, "to-unpublish"); err != nil {
		t.Fatalf("republished entry: %v", err)
	}
}
