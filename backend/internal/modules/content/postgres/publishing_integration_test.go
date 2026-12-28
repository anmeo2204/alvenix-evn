package postgres

import (
	"errors"
	"slices"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/shared/apperror"
)

func isNotFound(err error) bool {
	var appErr *apperror.Error
	return errors.As(err, &appErr) && appErr.Kind == apperror.NotFound
}

// These tests need the dedicated local golang_core_test (see newSchemaPool) and
// skip without it.

// TestListStatusFilterAllFourStatuses: the List filter returns exactly the live
// rows of each of the four statuses, with their lifecycle columns, and the
// service accepts the four values.
func TestListStatusFilterAllFourStatuses(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)
	ids := map[content.Status][]string{}
	for _, status := range lcStates {
		for _, n := range []string{"a", "b"} {
			ids[status] = append(ids[status], lcInsert(t, ctx, pool, "filter-"+string(status)+"-"+n, status))
		}
	}
	// A soft-deleted row of every status never appears.
	for _, status := range lcStates {
		if err := repo.Delete(ctx, lcInsert(t, ctx, pool, "filter-deleted-"+string(status), status)); err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range lcStates {
		res, err := service.List(ctx, content.ListParams{Page: 1, PerPage: 100, Sort: content.SortTitle, Order: content.OrderAsc, Status: status})
		if err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		var got []string
		for _, c := range res.Items {
			got = append(got, c.ID)
			if c.Status != status {
				t.Fatalf("filter %s returned a %s row", status, c.Status)
			}
			lcConsistent(t, c)
		}
		slices.Sort(got)
		want := slices.Clone(ids[status])
		slices.Sort(want)
		if !slices.Equal(got, want) || res.Total != 2 {
			t.Fatalf("filter %s: got %v total %d, want %v", status, got, res.Total, want)
		}
	}
	all, err := service.List(ctx, content.ListParams{Page: 1, PerPage: 100, Sort: content.SortTitle, Order: content.OrderAsc})
	if err != nil || all.Total != 8 {
		t.Fatalf("no filter: total %d (%v), want 8", all.Total, err)
	}
}

// TestPatchStatusRulesOnPostgres: PATCH compares the sent status with the
// stored one and never writes it; title, slug and body edits keep status,
// scheduled_at and published_at; a missing row stays 404 before the status
// comparison.
func TestPatchStatusRulesOnPostgres(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := content.NewService(repo)

	for _, from := range lcStates {
		for _, sent := range lcStates {
			id := lcInsert(t, ctx, pool, "patch-"+string(from)+"-to-"+string(sent), from)
			before := lcSnapshot(t, ctx, pool, id)
			got, err := service.Update(ctx, id, content.UpdateInput{Status: str(string(sent))})
			if from != sent {
				if !lcIsStatusOneOf(err) {
					t.Fatalf("%s to %s: %v, want 400 status/oneof", from, sent, err)
				}
				if lcSnapshot(t, ctx, pool, id) != before {
					t.Fatalf("%s to %s: rejected PATCH changed the row", from, sent)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s to %s: %v", from, sent, err)
			}
			lcConsistent(t, got)
			stored := lcLoad(t, ctx, repo, id)
			if got.Status != from || !lcTimeEq(got.ScheduledAt, stored.ScheduledAt) || !lcTimeEq(got.PublishedAt, stored.PublishedAt) {
				t.Fatalf("same status %s: %+v", from, got)
			}
		}
	}

	// Title, slug and body edits keep the lifecycle columns, also without a status.
	for _, from := range lcStates {
		id := lcInsert(t, ctx, pool, "edit-"+string(from), from)
		before := lcLoad(t, ctx, repo, id)
		got, err := service.Update(ctx, id, content.UpdateInput{Title: str("Renamed " + string(from)), Body: str("new body")})
		if err != nil {
			t.Fatalf("%s: %v", from, err)
		}
		lcConsistent(t, got)
		if got.Status != from || !lcTimeEq(got.ScheduledAt, before.ScheduledAt) || !lcTimeEq(got.PublishedAt, before.PublishedAt) {
			t.Fatalf("%s: title PATCH changed the lifecycle: %+v want %+v", from, got, before)
		}
		if from == content.StatusPublished && (got.PublishedAt == nil || !got.PublishedAt.Equal(lcPast.Add(30*time.Minute))) {
			t.Fatalf("published_at = %s, want the stored value kept", lcTimeStr(got.PublishedAt))
		}
		if !got.UpdatedAt.After(before.UpdatedAt) {
			t.Fatalf("%s: updated_at not advanced", from)
		}
	}

	// Not found wins over the status comparison.
	if _, err := service.Update(ctx, "00000000-0000-4000-8000-0000000000ff", content.UpdateInput{Status: str("published")}); !isNotFound(err) {
		t.Fatalf("missing row: %v", err)
	}
	gone := lcInsert(t, ctx, pool, "patch-deleted", content.StatusDraft)
	if err := repo.Delete(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(ctx, gone, content.UpdateInput{Status: str("published")}); !isNotFound(err) {
		t.Fatalf("soft-deleted row: %v", err)
	}
}

// TestServiceTransitionsRoundTripOnPostgres drives the six service
// transitions on a real row and checks the nine-field data the HTTP layer
// presents: scheduled_at and published_at follow the status.
func TestServiceTransitionsRoundTripOnPostgres(t *testing.T) {
	ctx, _, repo := newRepo(t)
	service := content.NewService(repo)
	created, err := service.Create(ctx, content.CreateInput{Title: "Journey", Slug: "journey"})
	if err != nil || created.Status != content.StatusDraft || created.ScheduledAt != nil || created.PublishedAt != nil {
		t.Fatalf("create: %+v %v", created, err)
	}
	at := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Microsecond)
	steps := []struct {
		name  string
		run   func() (content.Content, error)
		want  content.Status
		sched bool
		pub   bool
	}{
		{"schedule", func() (content.Content, error) { return service.Schedule(ctx, created.ID, at) }, content.StatusScheduled, true, false},
		{"reschedule", func() (content.Content, error) { return service.Schedule(ctx, created.ID, at.Add(time.Hour)) }, content.StatusScheduled, true, false},
		{"cancel-schedule", func() (content.Content, error) { return service.CancelSchedule(ctx, created.ID) }, content.StatusDraft, false, false},
		{"publish", func() (content.Content, error) { return service.Publish(ctx, created.ID) }, content.StatusPublished, false, true},
		{"unpublish", func() (content.Content, error) { return service.Unpublish(ctx, created.ID) }, content.StatusDraft, false, false},
		{"archive", func() (content.Content, error) { return service.Archive(ctx, created.ID) }, content.StatusArchived, false, false},
		{"restore", func() (content.Content, error) { return service.Restore(ctx, created.ID) }, content.StatusDraft, false, false},
	}
	for _, step := range steps {
		got, err := step.run()
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		lcConsistent(t, got)
		if got.Status != step.want || (got.ScheduledAt != nil) != step.sched || (got.PublishedAt != nil) != step.pub {
			t.Fatalf("%s: %+v", step.name, got)
		}
	}
	rescheduled, err := service.Schedule(ctx, created.ID, at)
	if err != nil || rescheduled.ScheduledAt == nil || !rescheduled.ScheduledAt.Equal(at) {
		t.Fatalf("schedule again: %+v %v", rescheduled, err)
	}
}
