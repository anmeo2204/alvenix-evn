package content

import (
	"context"
	"reflect"
	"testing"

	"golang-core/backend/internal/shared/apperror"
)

var oneofStatus = []apperror.FieldError{{Field: "status", Code: "oneof"}}

func TestCreateStatusRules(t *testing.T) {
	for _, status := range []string{"published", "scheduled", "archived", "foo", "Draft", " draft"} {
		t.Run("rejects "+status, func(t *testing.T) {
			repo := &memoryRepo{}
			_, err := NewService(repo).Create(context.Background(), CreateInput{Title: "t", Slug: "a", Status: status})
			if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, oneofStatus) {
				t.Fatalf("fields = %+v", got)
			}
			if len(repo.created) != 0 {
				t.Fatal("rejected status reached the repository")
			}
		})
	}
	for _, status := range []string{"", "draft"} {
		t.Run("creates draft for "+status, func(t *testing.T) {
			repo := &memoryRepo{}
			got, err := NewService(repo).Create(context.Background(), CreateInput{Title: "t", Slug: "a", Status: status})
			if err != nil || got.Status != StatusDraft || len(repo.created) != 1 || repo.created[0].Status != StatusDraft {
				t.Fatalf("got %+v, %v", got, err)
			}
			if got.ScheduledAt != nil || got.PublishedAt != nil {
				t.Fatalf("lifecycle times set on a new draft: %+v", got)
			}
		})
	}
}

func TestListAcceptsEveryStatus(t *testing.T) {
	for _, status := range []Status{StatusDraft, StatusScheduled, StatusPublished, StatusArchived} {
		repo := &memoryRepo{}
		_, err := NewService(repo).List(context.Background(), ListParams{Page: 1, PerPage: 20, Sort: SortCreatedAt, Order: OrderDesc, Status: status})
		if err != nil || repo.lastList.Status != status {
			t.Fatalf("%s: err=%v forwarded=%q", status, err, repo.lastList.Status)
		}
	}
}

func seedStatus(status Status) *memoryRepo {
	repo := seedOne()
	repo.created[0].Status = status
	return repo
}

// TestUpdateStatusIsComparedNeverWritten: a sent status must equal the stored
// one; it is never passed to the repository, so PATCH cannot move an entry
// between statuses.
func TestUpdateStatusIsComparedNeverWritten(t *testing.T) {
	all := []Status{StatusDraft, StatusScheduled, StatusPublished, StatusArchived}
	for _, current := range all {
		for _, sent := range all {
			t.Run(string(current)+" to "+string(sent), func(t *testing.T) {
				repo := seedStatus(current)
				before := repo.created[0]
				got, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Title: ptr("New"), Status: ptr(string(sent))})
				if sent != current {
					if f := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(f, oneofStatus) {
						t.Fatalf("fields = %+v", f)
					}
					if len(repo.updates) != 0 || repo.created[0] != before {
						t.Fatal("rejected status reached Update or changed the row")
					}
					return
				}
				if err != nil || got.Status != current || got.Title != "New" {
					t.Fatalf("got %+v, %v", got, err)
				}
				if len(repo.updates) != 1 || repo.updates[0].Status != nil {
					t.Fatalf("Update params = %+v, want no status", repo.updates)
				}
			})
		}
	}
}

func TestUpdateStatusOnlyEqualToCurrentSucceeds(t *testing.T) {
	repo := seedStatus(StatusPublished)
	got, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Status: ptr("published")})
	if err != nil || got.Status != StatusPublished || len(repo.updates) != 1 || repo.updates[0] != (UpdateParams{}) {
		t.Fatalf("got %+v, %v, updates %+v", got, err, repo.updates)
	}
}

func TestUpdateKeepsLifecycleColumns(t *testing.T) {
	for _, status := range []Status{StatusScheduled, StatusPublished} {
		repo := seedStatus(status)
		at := updateTime
		repo.created[0].ScheduledAt, repo.created[0].PublishedAt = nil, nil
		if status == StatusScheduled {
			repo.created[0].ScheduledAt = &at
		} else {
			repo.created[0].PublishedAt = &at
		}
		got, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Title: ptr("Renamed")})
		if err != nil || got.Status != status || got.ScheduledAt != repo.created[0].ScheduledAt || got.PublishedAt != repo.created[0].PublishedAt {
			t.Fatalf("%s: got %+v, %v", status, got, err)
		}
		if repo.updates[0].Status != nil {
			t.Fatalf("%s: Update received a status", status)
		}
	}
}

// TestUpdateStatusOrder: id, then field validation, then the lookup (not found
// wins), then the comparison with the stored status.
func TestUpdateStatusOrder(t *testing.T) {
	t.Run("bad id before everything", func(t *testing.T) {
		repo := seedOne()
		_, err := NewService(repo).Update(context.Background(), "nope", UpdateInput{Status: ptr("published")})
		if f := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(f, []apperror.FieldError{{Field: "id", Code: "uuid"}}) || repo.lastByID != "" {
			t.Fatalf("fields = %+v lookup=%q", f, repo.lastByID)
		}
	})
	t.Run("field errors before the lookup", func(t *testing.T) {
		repo := seedOne()
		_, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Title: ptr(""), Status: ptr("foo")})
		want := []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "status", Code: "oneof"}}
		if f := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(f, want) || repo.lastByID != "" {
			t.Fatalf("fields = %+v lookup=%q", f, repo.lastByID)
		}
	})
	t.Run("not found before the comparison", func(t *testing.T) {
		repo := seedOne()
		_, err := NewService(repo).Update(context.Background(), "00000000-0000-4000-8000-0000000000ff", UpdateInput{Status: ptr("published")})
		fieldsOf(t, err, apperror.NotFound)
		repo.deleted = map[string]bool{testID: true}
		_, err = NewService(repo).Update(context.Background(), testID, UpdateInput{Status: ptr("published")})
		fieldsOf(t, err, apperror.NotFound)
		if len(repo.updates) != 0 {
			t.Fatal("not found reached Update")
		}
	})
	t.Run("no lookup without a status", func(t *testing.T) {
		repo := seedOne()
		if _, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Title: ptr("x")}); err != nil || repo.lastByID != "" {
			t.Fatalf("err=%v lookup=%q", err, repo.lastByID)
		}
	})
}
