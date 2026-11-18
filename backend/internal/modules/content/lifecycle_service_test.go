package content

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/shared/apperror"
)

var errLifecycleNotUsed = errors.New("lifecycle transitions are not used by these tests")

// The memoryRepo of service_test.go never exercises transitions; these methods
// only complete Repository for it.
func (r *memoryRepo) Publish(context.Context, string) (Content, error) {
	return Content{}, errLifecycleNotUsed
}
func (r *memoryRepo) Schedule(context.Context, string, time.Time) (Content, error) {
	return Content{}, errLifecycleNotUsed
}
func (r *memoryRepo) CancelSchedule(context.Context, string) (Content, error) {
	return Content{}, errLifecycleNotUsed
}
func (r *memoryRepo) Unpublish(context.Context, string) (Content, error) {
	return Content{}, errLifecycleNotUsed
}
func (r *memoryRepo) Archive(context.Context, string) (Content, error) {
	return Content{}, errLifecycleNotUsed
}
func (r *memoryRepo) Restore(context.Context, string) (Content, error) {
	return Content{}, errLifecycleNotUsed
}

// transitionRepo records the one transition call it receives. Methods outside
// the lifecycle come from the embedded nil Repository and must not be called.
type transitionRepo struct {
	Repository
	calls  []string
	ids    []string
	at     time.Time
	result Content
	err    error
}

func (r *transitionRepo) record(name, id string) (Content, error) {
	r.calls, r.ids = append(r.calls, name), append(r.ids, id)
	return r.result, r.err
}
func (r *transitionRepo) Publish(_ context.Context, id string) (Content, error) {
	return r.record("publish", id)
}
func (r *transitionRepo) Schedule(_ context.Context, id string, at time.Time) (Content, error) {
	r.at = at
	return r.record("schedule", id)
}
func (r *transitionRepo) CancelSchedule(_ context.Context, id string) (Content, error) {
	return r.record("cancel-schedule", id)
}
func (r *transitionRepo) Unpublish(_ context.Context, id string) (Content, error) {
	return r.record("unpublish", id)
}
func (r *transitionRepo) Archive(_ context.Context, id string) (Content, error) {
	return r.record("archive", id)
}
func (r *transitionRepo) Restore(_ context.Context, id string) (Content, error) {
	return r.record("restore", id)
}

var fixedNow = time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)

func lifecycleService(repo Repository) *Service {
	s := NewService(repo)
	s.now = func() time.Time { return fixedNow }
	return s
}

// transitionCalls runs every transition method through the service.
func transitionCalls(s *Service) map[string]func(id string) (Content, error) {
	ctx := context.Background()
	future := fixedNow.Add(time.Hour)
	return map[string]func(string) (Content, error){
		"publish":         func(id string) (Content, error) { return s.Publish(ctx, id) },
		"schedule":        func(id string) (Content, error) { return s.Schedule(ctx, id, future) },
		"cancel-schedule": func(id string) (Content, error) { return s.CancelSchedule(ctx, id) },
		"unpublish":       func(id string) (Content, error) { return s.Unpublish(ctx, id) },
		"archive":         func(id string) (Content, error) { return s.Archive(ctx, id) },
		"restore":         func(id string) (Content, error) { return s.Restore(ctx, id) },
	}
}

func TestTransitionSourceTable(t *testing.T) {
	want := map[Transition][]Status{
		TransitionPublish:        {StatusDraft, StatusScheduled},
		TransitionSchedule:       {StatusDraft, StatusScheduled},
		TransitionCancelSchedule: {StatusScheduled},
		TransitionUnpublish:      {StatusPublished},
		TransitionArchive:        {StatusDraft, StatusScheduled, StatusPublished},
		TransitionRestore:        {StatusArchived},
	}
	for tr, sources := range want {
		got := tr.Sources()
		if len(got) != len(sources) {
			t.Fatalf("%s sources = %v, want %v", tr, got, sources)
		}
		for i := range sources {
			if got[i] != sources[i] {
				t.Fatalf("%s sources = %v, want %v", tr, got, sources)
			}
		}
		got[0] = "mutated"
		if tr.Sources()[0] == "mutated" {
			t.Fatalf("%s Sources returned shared storage", tr)
		}
	}
	if len(Transition("unknown").Sources()) != 0 {
		t.Fatal("unknown transition has sources")
	}
}

func TestTransitionsRejectMalformedIDBeforeRepository(t *testing.T) {
	for name := range transitionCalls(lifecycleService(&transitionRepo{})) {
		for _, bad := range []string{"", "not-a-uuid", testID + "0", " " + testID} {
			repo := &transitionRepo{}
			_, err := transitionCalls(lifecycleService(repo))[name](bad)
			fields := fieldsOf(t, err, apperror.Validation)
			if len(fields) != 1 || fields[0] != (apperror.FieldError{Field: "id", Code: "uuid"}) {
				t.Fatalf("%s(%q) fields = %v", name, bad, fields)
			}
			if len(repo.calls) != 0 {
				t.Fatalf("%s(%q) reached the repository", name, bad)
			}
		}
	}
}

func TestTransitionsLowercaseIDAndReturnRepositoryResult(t *testing.T) {
	upper := strings.ToUpper(testID)
	for name := range transitionCalls(lifecycleService(&transitionRepo{})) {
		repo := &transitionRepo{result: Content{ID: testID, Status: StatusArchived}}
		got, err := transitionCalls(lifecycleService(repo))[name](upper)
		if err != nil || got != repo.result {
			t.Fatalf("%s = %+v, %v", name, got, err)
		}
		if len(repo.calls) != 1 || repo.calls[0] != name || repo.ids[0] != testID {
			t.Fatalf("%s repository calls %v ids %v", name, repo.calls, repo.ids)
		}
	}
}

func TestScheduleRejectsPastAndEqualTime(t *testing.T) {
	for name, at := range map[string]time.Time{
		"equal":    fixedNow,
		"past":     fixedNow.Add(-time.Nanosecond),
		"far past": fixedNow.Add(-24 * time.Hour),
		"zero":     {},
	} {
		repo := &transitionRepo{}
		_, err := lifecycleService(repo).Schedule(context.Background(), testID, at)
		fields := fieldsOf(t, err, apperror.Validation)
		if len(fields) != 1 || fields[0] != (apperror.FieldError{Field: "scheduled_at", Code: "min"}) {
			t.Fatalf("%s fields = %v", name, fields)
		}
		if len(repo.calls) != 0 {
			t.Fatalf("%s reached the repository", name)
		}
	}
}

func TestScheduleReportsIDAndTimeTogether(t *testing.T) {
	_, err := lifecycleService(&transitionRepo{}).Schedule(context.Background(), "bad", fixedNow)
	fields := fieldsOf(t, err, apperror.Validation)
	want := []apperror.FieldError{{Field: "id", Code: "uuid"}, {Field: "scheduled_at", Code: "min"}}
	if len(fields) != 2 || fields[0] != want[0] || fields[1] != want[1] {
		t.Fatalf("fields = %v, want %v", fields, want)
	}
}

func TestScheduleAcceptsFutureTimeAndPassesUTC(t *testing.T) {
	zone := time.FixedZone("ICT", 7*3600)
	at := fixedNow.Add(time.Nanosecond).In(zone)
	repo := &transitionRepo{result: Content{ID: testID, Status: StatusScheduled}}
	got, err := lifecycleService(repo).Schedule(context.Background(), testID, at)
	if err != nil || got != repo.result {
		t.Fatalf("Schedule = %+v, %v", got, err)
	}
	if !repo.at.Equal(at) || repo.at.Location() != time.UTC {
		t.Fatalf("repository got %v (%v), want %v in UTC", repo.at, repo.at.Location(), at.UTC())
	}
}

func TestNewServiceUsesRealClock(t *testing.T) {
	repo := &transitionRepo{}
	s := NewService(repo)
	if _, err := s.Schedule(context.Background(), testID, time.Now().Add(-time.Minute)); err == nil {
		t.Fatal("past time accepted with the default clock")
	}
	if _, err := s.Schedule(context.Background(), testID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("future time rejected with the default clock: %v", err)
	}
}

func TestTransitionErrorsAreTranslated(t *testing.T) {
	secret := errors.New("driver detail: relation contents secret")
	for _, tc := range []struct {
		name    string
		err     error
		kind    apperror.Kind
		message string
		sentry  error
	}{
		{"not found", ErrNotFound, apperror.NotFound, "Content not found", ErrNotFound},
		{"invalid state", ErrInvalidState, apperror.Conflict, "Content status does not allow this action", ErrInvalidState},
		{"wrapped invalid state", errors.Join(errors.New("wrapped"), ErrInvalidState), apperror.Conflict, "Content status does not allow this action", ErrInvalidState},
		{"other", secret, apperror.Internal, "", secret},
	} {
		for name := range transitionCalls(lifecycleService(&transitionRepo{})) {
			repo := &transitionRepo{err: tc.err}
			_, err := transitionCalls(lifecycleService(repo))[name](testID)
			var appErr *apperror.Error
			if !errors.As(err, &appErr) || appErr.Kind != tc.kind {
				t.Fatalf("%s/%s: %v", tc.name, name, err)
			}
			if appErr.PublicMessage != tc.message {
				t.Fatalf("%s/%s message = %q, want %q", tc.name, name, appErr.PublicMessage, tc.message)
			}
			if !errors.Is(err, tc.sentry) {
				t.Fatalf("%s/%s lost its cause", tc.name, name)
			}
			if strings.Contains(appErr.PublicMessage, "driver") || strings.Contains(appErr.PublicMessage, "wrapped") {
				t.Fatalf("%s/%s leaks the cause in %q", tc.name, name, appErr.PublicMessage)
			}
		}
	}
}
