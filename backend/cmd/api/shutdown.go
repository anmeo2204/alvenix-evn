package main

import (
	"context"
	"log/slog"
	"sync"
)

// httpServer is the part of *http.Server that shutdown uses.
type httpServer interface {
	Shutdown(ctx context.Context) error
	Close() error
}

// shutdowner is the stop method every background worker has.
type shutdowner interface {
	Shutdown(ctx context.Context) error
}

// backgroundWorker is a named worker stopped by shutdown.
type backgroundWorker struct {
	name   string
	worker shutdowner
}

// shutdown stops the HTTP server and all background workers concurrently under
// the one ctx (the shared limit) and returns the process exit code: 0 only when
// everything stopped in time, 1 otherwise. A failed HTTP shutdown falls back to
// Close. The caller closes the database pool after it returns.
func shutdown(ctx context.Context, server httpServer, logger *slog.Logger, workers ...backgroundWorker) int {
	var httpErr error
	errs := make([]error, len(workers))
	var wg sync.WaitGroup
	wg.Add(1 + len(workers))
	go func() { defer wg.Done(); httpErr = server.Shutdown(ctx) }()
	for i, w := range workers {
		go func() { defer wg.Done(); errs[i] = w.worker.Shutdown(ctx) }()
	}
	wg.Wait()

	code := 0
	if httpErr != nil {
		logger.Error("HTTP shutdown failed", "error", httpErr)
		if closeErr := server.Close(); closeErr != nil {
			logger.Error("HTTP close failed", "error", closeErr)
		}
		code = 1
	} else {
		logger.Info("HTTP shutdown complete")
	}
	for i, w := range workers {
		if errs[i] != nil {
			// Fixed message: the error text is not logged.
			logger.Error("background worker did not stop in time", "worker", w.name)
			code = 1
		} else {
			logger.Info("background worker stopped", "worker", w.name)
		}
	}
	return code
}
