package postgres

import (
	"errors"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
)

func TestUndeletePurgeListDeleted(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	scheduled := lcInsert(t, ctx, pool, "sd-scheduled", content.StatusScheduled)
	published := lcInsert(t, ctx, pool, "sd-published", content.StatusPublished)
	live := lcInsert(t, ctx, pool, "sd-live", content.StatusDraft)
	for _, id := range []string{scheduled, published} {
		if err := repo.Delete(ctx, id); err != nil {
			t.Fatal(err)
		}
	}

	// Live rows are not found by Undelete, Purge or ListDeleted.
	if _, err := repo.Undelete(ctx, live); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("undelete live: %v", err)
	}
	if err := repo.Purge(ctx, live); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("purge live: %v", err)
	}
	list, err := repo.ListDeleted(ctx, 1, 10)
	if err != nil || list.Total != 2 || len(list.Items) != 2 {
		t.Fatalf("list %+v %v", list, err)
	}
	for _, item := range list.Items {
		if item.DeletedAt.IsZero() || item.DeletedAt.Location() != time.UTC {
			t.Fatalf("deleted_at %v", item.DeletedAt)
		}
	}
	if page, _ := repo.ListDeleted(ctx, 2, 1); page.Total != 2 || len(page.Items) != 1 {
		t.Fatalf("paging %+v", page)
	}

	// Undelete keeps status and lifecycle times and bumps updated_at.
	before, _ := repo.Undelete(ctx, scheduled)
	if before.Status != content.StatusScheduled || before.ScheduledAt == nil || !before.UpdatedAt.After(lcPast.Add(time.Hour)) {
		t.Fatalf("undeleted %+v", before)
	}
	if _, err := repo.ByID(ctx, scheduled); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Undelete(ctx, scheduled); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("second undelete: %v", err)
	}

	// Media references block Purge and leave the row unchanged.
	mid := visibilityMedia(t, ctx, pool)
	visibilityLink(t, ctx, pool, published, mid, "attachment")
	snapshot := lcSnapshot(t, ctx, pool, published)
	if err := repo.Purge(ctx, published); !errors.Is(err, content.ErrReferenced) {
		t.Fatalf("purge referenced: %v", err)
	}
	if lcSnapshot(t, ctx, pool, published) != snapshot {
		t.Fatal("row changed by rejected purge")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM content_media WHERE content_id=$1`, published); err != nil {
		t.Fatal(err)
	}
	if err := repo.Purge(ctx, published); err != nil {
		t.Fatal(err)
	}
	// After purge the slug is free again.
	if _, err := repo.Create(ctx, content.Content{Title: "Again", Slug: "sd-published", Body: "b", Status: content.StatusDraft}); err != nil {
		t.Fatalf("slug not released: %v", err)
	}
}
