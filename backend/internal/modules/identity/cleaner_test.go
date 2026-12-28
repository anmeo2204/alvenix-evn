package identity

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type countingCleaner struct {
	calls atomic.Int32
	err   error
	block bool
}

func (c *countingCleaner) CleanupSessions(ctx context.Context) (int64, error) {
	c.calls.Add(1)
	if c.block {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	return 1, c.err
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSessionCleanerRunsImmediatelyThenPeriodicallyAndSurvivesErrors(t *testing.T) {
	svc := &countingCleaner{err: errors.New("boom")}
	c := NewSessionCleaner(svc, 5*time.Millisecond, quiet())
	c.Start()
	c.Start() // no-op
	deadline := time.Now().Add(2 * time.Second)
	for svc.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if svc.calls.Load() < 3 {
		t.Fatalf("only %d passes; errors must not stop the loop", svc.calls.Load())
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	n := svc.calls.Load()
	time.Sleep(30 * time.Millisecond)
	if svc.calls.Load() != n {
		t.Fatal("pass ran after shutdown")
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal("second shutdown", err)
	}
}

func TestSessionCleanerShutdownCancelsInFlightPass(t *testing.T) {
	c := NewSessionCleaner(&countingCleaner{block: true}, time.Hour, quiet())
	c.Start()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSessionCleanerShutdownWithoutStart(t *testing.T) {
	if err := NewSessionCleaner(&countingCleaner{}, time.Hour, nil).Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
