package content

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// None of these tests needs a database or the real 30s interval.

const testWait = 5 * time.Second

// logEntry is one captured log record.
type logEntry struct {
	level slog.Level
	msg   string
	attrs map[string]string
}

type recorder struct {
	mu      sync.Mutex
	entries []logEntry
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler       { return r }
func (r *recorder) WithGroup(string) slog.Handler            { return r }
func (r *recorder) Handle(_ context.Context, rec slog.Record) error {
	e := logEntry{level: rec.Level, msg: rec.Message, attrs: map[string]string{}}
	rec.Attrs(func(a slog.Attr) bool {
		e.attrs[a.Key] = a.Value.String()
		return true
	})
	r.mu.Lock()
	r.entries = append(r.entries, e)
	r.mu.Unlock()
	return nil
}

func (r *recorder) all() []logEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.entries)
}

// text flattens every captured message and attribute for absence checks.
func (r *recorder) text() string {
	var b strings.Builder
	for _, e := range r.all() {
		fmt.Fprintf(&b, "%s %v|", e.msg, e.attrs)
	}
	return b.String()
}

func newTestPublisher(repo DuePublisher, interval time.Duration) (*ScheduledPublisher, *recorder) {
	rec := &recorder{}
	p := NewScheduledPublisher(repo, interval, slog.New(rec))
	p.pause = 5 * time.Millisecond
	p.abortReserve = 50 * time.Millisecond
	return p, rec
}

// fakeDue is a repository double. due is the number of rows still due; each call
// publishes min(limit, due). fn, when set, replaces that behaviour.
type fakeDue struct {
	mu          sync.Mutex
	due         int
	starts      []time.Time
	ends        []time.Time
	returned    []int
	limits      []int
	fn          func(ctx context.Context, call int) (int, error)
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
	called      chan int // call number, buffered; signals each call start
}

func newFakeDue(due int) *fakeDue { return &fakeDue{due: due, called: make(chan int, 1024)} }

func (f *fakeDue) PublishDue(ctx context.Context, limit int) (int, error) {
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		m := f.maxInFlight.Load()
		if n <= m || f.maxInFlight.CompareAndSwap(m, n) {
			break
		}
	}
	f.mu.Lock()
	f.starts = append(f.starts, time.Now())
	f.limits = append(f.limits, limit)
	call := len(f.starts)
	f.mu.Unlock()
	f.called <- call

	var got int
	var err error
	if f.fn != nil {
		got, err = f.fn(ctx, call)
	} else {
		f.mu.Lock()
		got = min(limit, f.due)
		f.due -= got
		f.mu.Unlock()
	}
	f.mu.Lock()
	f.ends = append(f.ends, time.Now())
	f.returned = append(f.returned, got)
	f.mu.Unlock()
	return got, err
}

func (f *fakeDue) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.starts)
}

func awaitCall(t *testing.T, f *fakeDue, want int) {
	t.Helper()
	timeout := time.After(testWait)
	for {
		select {
		case n := <-f.called:
			if n >= want {
				return
			}
		case <-timeout:
			t.Fatalf("call %d did not happen within %s", want, testWait)
		}
	}
}

// runInBackground runs p.Run and returns a channel closed when Run returns.
func runInBackground(p *ScheduledPublisher, ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	return done
}

func awaitDone(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatalf("%s did not finish within %s", what, testWait)
	}
}

// settle gives a loop that would misbehave time to do so.
func settle() { time.Sleep(60 * time.Millisecond) }

func TestPublisherBacklogRunsSequentialBatchesAndEndsOnShortBatch(t *testing.T) {
	repo := newFakeDue(120)
	p, rec := newTestPublisher(repo, time.Hour)
	p.pause = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 3)
	settle() // the pass ended on the 20-row batch: no fourth call before the 1h tick
	cancel()
	awaitDone(t, done, "Run")

	repo.mu.Lock()
	defer repo.mu.Unlock()
	if !slices.Equal(repo.returned, []int{50, 50, 20}) || !slices.Equal(repo.limits, []int{50, 50, 50}) {
		t.Fatalf("returned %v limits %v, want [50 50 20] and limit 50 each", repo.returned, repo.limits)
	}
	for i := 1; i < len(repo.starts); i++ {
		if gap := repo.starts[i].Sub(repo.ends[i-1]); gap < p.pause {
			t.Fatalf("batch %d started %s after the previous one ended, want at least the %s pause", i, gap, p.pause)
		}
	}
	if repo.maxInFlight.Load() != 1 {
		t.Fatalf("max batches in flight = %d", repo.maxInFlight.Load())
	}
	published := 0
	for _, e := range rec.all() {
		if e.level == slog.LevelInfo {
			published++
			if e.msg != "scheduled content published" || len(e.attrs) != 1 || e.attrs["count"] != "120" {
				t.Fatalf("info log %+v, want only count=120", e)
			}
		}
	}
	if published != 1 {
		t.Fatalf("%d info lines, want one per pass", published)
	}
}

func TestPublisherNothingDueLogsNothing(t *testing.T) {
	repo := newFakeDue(0)
	p, rec := newTestPublisher(repo, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 1)
	settle()
	cancel()
	awaitDone(t, done, "Run")
	if len(rec.all()) != 0 || repo.callCount() != 1 {
		t.Fatalf("logs %v calls %d, want none and 1", rec.all(), repo.callCount())
	}
}

func TestPublisherFirstPassRunsImmediately(t *testing.T) {
	repo := newFakeDue(1)
	p, _ := newTestPublisher(repo, time.Hour) // the first tick is an hour away
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 1)
	cancel()
	awaitDone(t, done, "Run")
}

func TestPublisherStartsAPassEveryInterval(t *testing.T) {
	repo := newFakeDue(0)
	p, _ := newTestPublisher(repo, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 3)
	cancel()
	awaitDone(t, done, "Run")
}

func TestPublisherNeverRunsTwoBatchesAtOnce(t *testing.T) {
	repo := newFakeDue(0)
	repo.fn = func(ctx context.Context, call int) (int, error) {
		time.Sleep(3 * time.Millisecond) // slower than the 1ms interval and always full
		return publishBatchSize, nil
	}
	p, _ := newTestPublisher(repo, time.Millisecond)
	p.pause = 0
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 20)
	cancel()
	awaitDone(t, done, "Run")
	if repo.maxInFlight.Load() != 1 {
		t.Fatalf("max batches in flight = %d, want 1", repo.maxInFlight.Load())
	}
}

func TestPublisherChecksContextBeforeEveryBatch(t *testing.T) {
	repo := newFakeDue(0)
	ctx, cancel := context.WithCancel(context.Background())
	repo.fn = func(context.Context, int) (int, error) {
		cancel() // cancelled while the batch runs; the batch was full
		return publishBatchSize, nil
	}
	p, _ := newTestPublisher(repo, time.Hour)
	p.pause = 0 // the pause timer is ready at once, so only the pre-batch check can stop it
	done := runInBackground(p, ctx)
	awaitDone(t, done, "Run")
	if repo.callCount() != 1 {
		t.Fatalf("%d batches, want 1: none may start after cancel", repo.callCount())
	}
}

func TestPublisherChecksContextDuringPause(t *testing.T) {
	repo := newFakeDue(1000)
	p, _ := newTestPublisher(repo, time.Hour)
	p.pause = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 1)
	settle()
	cancel()
	awaitDone(t, done, "Run (blocked in the 1h pause)")
	if repo.callCount() != 1 {
		t.Fatalf("%d batches, want 1", repo.callCount())
	}
}

// failure is an error whose text must never reach a log.
type failure struct {
	state, constraint string
	cause             error
}

func (e *failure) Error() string          { return "SELECT secret FROM contents WHERE password='hunter2': boom" }
func (e *failure) SQLState() string       { return e.state }
func (e *failure) ConstraintName() string { return e.constraint }
func (e *failure) Unwrap() error          { return e.cause }

func TestPublisherBatchErrorIsLoggedSafelyAndNextCycleRuns(t *testing.T) {
	repo := newFakeDue(0)
	repo.fn = func(_ context.Context, call int) (int, error) {
		if call == 1 {
			return 0, fmt.Errorf("publish due: %w", &failure{state: "23514", constraint: "contents_lifecycle_check"})
		}
		return 0, nil
	}
	p, rec := newTestPublisher(repo, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 3) // the error did not stop the worker: later cycles run
	cancel()
	awaitDone(t, done, "Run")

	var errs []logEntry
	for _, e := range rec.all() {
		if e.level == slog.LevelError {
			errs = append(errs, e)
		}
	}
	if len(errs) != 1 || errs[0].msg != "scheduled publish batch failed" {
		t.Fatalf("error logs %+v, want one fixed message", errs)
	}
	want := map[string]string{"cause_type": "*content.failure", "sqlstate": "23514", "constraint": "contents_lifecycle_check"}
	if fmt.Sprint(errs[0].attrs) != fmt.Sprint(want) {
		t.Fatalf("attrs %v, want %v", errs[0].attrs, want)
	}
	for _, leak := range []string{"SELECT", "hunter2", "secret", "boom", "FROM contents"} {
		if strings.Contains(rec.text(), leak) {
			t.Fatalf("log leaks %q: %s", leak, rec.text())
		}
	}
}

func TestPublisherErrorEndsPassButKeepsPublishedCountLog(t *testing.T) {
	repo := newFakeDue(0)
	repo.fn = func(_ context.Context, call int) (int, error) {
		if call == 1 {
			return publishBatchSize, nil
		}
		return 0, errors.New("driver text")
	}
	p, rec := newTestPublisher(repo, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := runInBackground(p, ctx)
	awaitCall(t, repo, 2)
	settle()
	cancel()
	awaitDone(t, done, "Run")
	if repo.callCount() != 2 {
		t.Fatalf("%d batches, want 2: an error ends the pass", repo.callCount())
	}
	var infos int
	for _, e := range rec.all() {
		if e.level == slog.LevelInfo {
			infos++
			if len(e.attrs) != 1 || e.attrs["count"] != "50" {
				t.Fatalf("info %+v, want only count=50", e)
			}
		}
	}
	if infos != 1 || strings.Contains(rec.text(), "driver text") {
		t.Fatalf("infos %d, log %s", infos, rec.text())
	}
}

func TestFailureAttrsRejectUnsafeValues(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"valid", &failure{state: "40001", constraint: "a_b_1"}, "[cause_type *content.failure sqlstate 40001 constraint a_b_1]"},
		{"lowercase state", &failure{state: "4000a", constraint: "ok"}, "[cause_type *content.failure constraint ok]"},
		{"long state", &failure{state: "400011", constraint: ""}, "[cause_type *content.failure]"},
		{"spaced constraint", &failure{state: "", constraint: "x y; DROP"}, "[cause_type *content.failure]"},
		{"plain error", errors.New("secret"), "[cause_type *errors.errorString]"},
		{"deepest cause", fmt.Errorf("a: %w", fmt.Errorf("b: %w", context.DeadlineExceeded)), "[cause_type context.deadlineExceededError]"},
	}
	for _, tc := range cases {
		if got := fmt.Sprint(failureAttrs(tc.err)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestPublisherShutdownLetsBatchInFlightFinish(t *testing.T) {
	release := make(chan struct{})
	repo := newFakeDue(0)
	var batchCtxErr atomic.Value
	repo.fn = func(ctx context.Context, call int) (int, error) {
		if call == 1 {
			<-release
			batchCtxErr.Store(fmt.Sprint(ctx.Err()))
			return 7, nil
		}
		return 0, nil
	}
	p, rec := newTestPublisher(repo, time.Hour)
	p.Start()
	awaitCall(t, repo, 1)

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- p.Shutdown(ctx) }()
	select {
	case err := <-result:
		t.Fatalf("Shutdown returned %v while a batch was still running", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
	case <-time.After(testWait):
		t.Fatal("Shutdown did not return")
	}
	if batchCtxErr.Load() != "<nil>" {
		t.Fatalf("batch context was cancelled early: %v", batchCtxErr.Load())
	}
	if repo.callCount() != 1 {
		t.Fatalf("%d batches, want 1: nothing starts after Shutdown", repo.callCount())
	}
	if text := rec.text(); !strings.Contains(text, "count:7") || strings.Contains(text, "failed") {
		t.Fatalf("log %s, want the published count and no failure", text)
	}
}

func TestPublisherShutdownCancelsHungBatchBeforeDeadline(t *testing.T) {
	repo := newFakeDue(0)
	repo.fn = func(ctx context.Context, _ int) (int, error) {
		<-ctx.Done() // a stuck query that only the context frees
		return 0, fmt.Errorf("publish due: %w", ctx.Err())
	}
	p, rec := newTestPublisher(repo, time.Hour)
	p.abortReserve = 300 * time.Millisecond
	p.Start()
	awaitCall(t, repo, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if err := p.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if took := time.Since(begin); took < 250*time.Millisecond || took > 550*time.Millisecond {
		t.Fatalf("Shutdown took %s, want the batch cancelled about 300ms in (deadline minus reserve)", took)
	}
	if strings.Contains(rec.text(), "failed") {
		t.Fatalf("a cancelled batch was logged as a failure: %s", rec.text())
	}
}

func TestPublisherShutdownReportsBatchThatIgnoresItsContext(t *testing.T) {
	release := make(chan struct{})
	repo := newFakeDue(0)
	repo.fn = func(context.Context, int) (int, error) {
		<-release
		return 0, nil
	}
	p, _ := newTestPublisher(repo, time.Hour)
	p.Start()
	awaitCall(t, repo, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	begin := time.Now()
	err := p.Shutdown(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown = %v, want an error wrapping the deadline", err)
	}
	if time.Since(begin) > time.Second {
		t.Fatalf("Shutdown took %s: it must not wait past its context", time.Since(begin))
	}
	close(release) // no goroutine is left behind
	again, cancelAgain := context.WithTimeout(context.Background(), testWait)
	defer cancelAgain()
	if err := p.Shutdown(again); err != nil {
		t.Fatalf("second Shutdown after the batch ended: %v", err)
	}
}

func TestPublisherShutdownWithoutDeadlineCancelsBatchWhenContextEnds(t *testing.T) {
	repo := newFakeDue(0)
	repo.fn = func(ctx context.Context, _ int) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	p, _ := newTestPublisher(repo, time.Hour)
	p.Start()
	awaitCall(t, repo, 1)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- p.Shutdown(ctx) }()
	select {
	case <-result:
		t.Fatal("Shutdown returned before its context ended")
	case <-time.After(30 * time.Millisecond):
	}
	cancel()
	select {
	case <-result: // nil or the context error, depending on which side wins
	case <-time.After(testWait):
		t.Fatal("Shutdown did not return after its context ended")
	}
	awaitDone(t, p.done, "worker goroutine")
}

func TestPublisherShutdownIsSafeWithoutStartAndRepeatable(t *testing.T) {
	p, _ := newTestPublisher(newFakeDue(0), time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	if err := p.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown without Start: %v", err)
	}

	repo := newFakeDue(0)
	p, _ = newTestPublisher(repo, time.Hour)
	p.Start()
	p.Start() // a second Start must not start a second loop
	awaitCall(t, repo, 1)
	for i := 0; i < 3; i++ {
		if err := p.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown #%d: %v", i+1, err)
		}
	}
	p.Start() // no restart after Shutdown
	settle()
	if repo.callCount() != 1 {
		t.Fatalf("%d batches, want exactly the first pass", repo.callCount())
	}
}

func TestNewScheduledPublisherDefaults(t *testing.T) {
	p := NewScheduledPublisher(newFakeDue(0), 0, nil)
	if p.interval != DefaultPublishInterval || DefaultPublishInterval != 30*time.Second {
		t.Fatalf("interval %s", p.interval)
	}
	if p.pause != 25*time.Millisecond || p.abortReserve != 2*time.Second || publishBatchSize != 50 || p.logger == nil {
		t.Fatalf("defaults: pause %s reserve %s", p.pause, p.abortReserve)
	}
}

type progressDue struct{ calls int }

func (f *progressDue) PublishDue(context.Context, int) (int, error) {
	panic("worker must use claimed progress")
}
func (f *progressDue) PublishDueBatch(context.Context, int) (int, int, error) {
	f.calls++
	switch f.calls {
	case 1, 2:
		return 50, 0, nil
	case 3:
		return 50, 50, nil
	default:
		return 3, 3, nil
	}
}
func TestPublisherDrainsPastBlockedBatches(t *testing.T) {
	f := &progressDue{}
	p, logs := newTestPublisher(f, time.Hour)
	p.pass(context.Background(), context.Background())
	if f.calls != 4 || !strings.Contains(logs.text(), "53") {
		t.Fatalf("calls=%d logs=%s", f.calls, logs.text())
	}
}
