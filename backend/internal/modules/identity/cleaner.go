package identity

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// sessionCleanupTimeout bounds one cleanup pass.
const sessionCleanupTimeout = 30 * time.Second

type sessionCleaner interface {
	CleanupSessions(context.Context) (int64, error)
}

// SessionCleaner deletes expired sessions every interval. The delete is
// idempotent, so several API instances (or cmd/cleanup-sessions) may overlap.
type SessionCleaner struct {
	service  sessionCleaner
	interval time.Duration
	logger   *slog.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func NewSessionCleaner(service sessionCleaner, interval time.Duration, logger *slog.Logger) *SessionCleaner {
	if logger == nil {
		logger = slog.Default()
	}
	return &SessionCleaner{service: service, interval: interval, logger: logger}
}

// Start runs one pass at once, then one per interval. A second call is a no-op.
func (c *SessionCleaner) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.done = cancel, make(chan struct{})
	go func() {
		defer close(c.done)
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		for {
			c.pass(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (c *SessionCleaner) pass(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, sessionCleanupTimeout)
	defer cancel()
	n, err := c.service.CleanupSessions(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil { // not caused by shutdown
			// Fixed message: the error text may contain SQL or values.
			c.logger.Error("session cleanup failed", "cause_type", fmt.Sprintf("%T", err))
		}
	case n > 0:
		c.logger.Info("expired sessions removed", "count", n)
	}
}

// Shutdown cancels the loop and waits for it until ctx ends. Safe if Start was
// never called, and safe to call repeatedly.
func (c *SessionCleaner) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if done == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("session cleaner still running: %w", ctx.Err())
	}
}
