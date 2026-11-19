package content

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sync"
	"time"
)

const (
	// DefaultPublishInterval is the pause between the start of two passes. The
	// caller (cmd/api) passes it; there is no environment variable for it.
	DefaultPublishInterval = 30 * time.Second

	// publishBatchSize is the most rows one batch (one transaction) publishes.
	publishBatchSize = 50
	// publishBatchPause separates two consecutive batches of one pass.
	publishBatchPause = 25 * time.Millisecond
	// publishAbortReserve is the part of the shutdown limit kept for cancelling
	// a hung batch and rolling it back: the batch context is cancelled this long
	// before the shutdown deadline.
	publishAbortReserve = 2 * time.Second
)

// DuePublisher publishes up to limit scheduled entries whose scheduled_at has
// passed in one transaction and returns how many rows it published.
type DuePublisher interface {
	PublishDue(ctx context.Context, limit int) (int, error)
}

// ScheduledPublisher publishes due scheduled content in the background. One
// goroutine runs passes and batches strictly one after another, so a slow pass
// never overlaps the next one. Several instances (or API processes) may run
// against one database: the repository claims rows with SKIP LOCKED.
type ScheduledPublisher struct {
	repo     DuePublisher
	interval time.Duration
	logger   *slog.Logger

	// Same-package tests replace these so they never wait for the real values.
	pause        time.Duration
	abortReserve time.Duration

	mu          sync.Mutex
	started     bool
	stop        context.Context // no new pass or batch starts once cancelled
	stopCancel  context.CancelFunc
	batchCancel context.CancelFunc // cancels the context of a batch in flight
	done        chan struct{}
}

// NewScheduledPublisher builds a worker that starts a pass every interval. A
// non-positive interval falls back to DefaultPublishInterval.
func NewScheduledPublisher(repo DuePublisher, interval time.Duration, logger *slog.Logger) *ScheduledPublisher {
	if interval <= 0 {
		interval = DefaultPublishInterval
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &ScheduledPublisher{
		repo: repo, interval: interval, logger: logger,
		pause: publishBatchPause, abortReserve: publishAbortReserve,
	}
}

// Run blocks until ctx is cancelled. The first pass starts at once, then one
// starts every interval. Cancelling ctx also cancels a batch in flight; use
// Start and Shutdown to let that batch finish first.
func (p *ScheduledPublisher) Run(ctx context.Context) { p.loop(ctx, ctx) }

// Start runs the loop in a goroutine. Calling it again is a no-op.
func (p *ScheduledPublisher) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started {
		return
	}
	p.started = true
	stop, stopCancel := context.WithCancel(context.Background())
	batch, batchCancel := context.WithCancel(context.Background())
	p.stop, p.stopCancel, p.batchCancel = stop, stopCancel, batchCancel
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		defer batchCancel()
		p.loop(stop, batch)
	}()
}

// Shutdown stops new passes and batches at once. A batch in flight may finish;
// its context is cancelled abortReserve before the deadline of ctx (at ctx.Done
// when ctx has no deadline), so cancel and rollback still fit in the limit. It
// returns nil when the goroutine exited before ctx expired, and an error
// otherwise. It never waits longer than ctx allows, is safe when Start was never
// called and may be called repeatedly.
func (p *ScheduledPublisher) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if !p.started {
		p.mu.Unlock()
		return nil
	}
	stopCancel, batchCancel, done := p.stopCancel, p.batchCancel, p.done
	p.mu.Unlock()

	stopCancel()
	if deadline, ok := ctx.Deadline(); ok {
		timer := time.AfterFunc(time.Until(deadline)-p.abortReserve, batchCancel)
		defer timer.Stop()
	} else {
		defer context.AfterFunc(ctx, batchCancel)()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		batchCancel()
		select {
		case <-done:
			return nil
		default:
		}
		return fmt.Errorf("scheduled publisher still running: %w", ctx.Err())
	}
}

// loop runs passes until stop is cancelled. batch is the context given to the
// repository.
func (p *ScheduledPublisher) loop(stop, batch context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		p.pass(stop, batch)
		select {
		case <-stop.Done():
			return
		case <-ticker.C:
		}
	}
}

// pass publishes batches until one is short, an error occurs or stop is
// cancelled. stop is checked before every batch and during the pause.
func (p *ScheduledPublisher) pass(stop, batch context.Context) {
	total := 0
	defer func() {
		if total > 0 {
			p.logger.Info("scheduled content published", "count", total)
		}
	}()
	for {
		if stop.Err() != nil {
			return
		}
		var n, claimed int
		var err error
		if progress, ok := p.repo.(interface {
			PublishDueBatch(context.Context, int) (int, int, error)
		}); ok {
			claimed, n, err = progress.PublishDueBatch(batch, publishBatchSize)
		} else {
			n, err = p.repo.PublishDue(batch, publishBatchSize)
			claimed = n
		}
		total += n
		if err != nil {
			if batch.Err() == nil {
				p.logger.Error("scheduled publish batch failed", failureAttrs(err)...)
			}
			return
		}
		if claimed < publishBatchSize {
			return
		}
		timer := time.NewTimer(p.pause)
		select {
		case <-stop.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

var (
	sqlstatePattern   = regexp.MustCompile(`^[0-9A-Z]{5}$`)
	constraintPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
)

// failureAttrs returns the only diagnostics a failed batch logs: the Go type of
// the deepest cause, and the SQLSTATE and constraint name when the chain exposes
// them through these local interfaces and they match strict patterns. It never
// reads Error() of any cause, which can contain SQL, values or credentials.
func failureAttrs(err error) []any {
	deepest := err
	for next := errors.Unwrap(deepest); next != nil; next = errors.Unwrap(deepest) {
		deepest = next
	}
	attrs := []any{"cause_type", fmt.Sprintf("%T", deepest)}
	var withState interface{ SQLState() string }
	if errors.As(err, &withState) {
		if state := withState.SQLState(); sqlstatePattern.MatchString(state) {
			attrs = append(attrs, "sqlstate", state)
		}
	}
	var withConstraint interface{ ConstraintName() string }
	if errors.As(err, &withConstraint) {
		if name := withConstraint.ConstraintName(); constraintPattern.MatchString(name) {
			attrs = append(attrs, "constraint", name)
		}
	}
	return attrs
}
