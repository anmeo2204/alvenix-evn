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

// backgroundWorker is the part of *content.ScheduledPublisher that shutdown uses.
type backgroundWorker interface {
	Shutdown(ctx context.Context) error
}

// shutdown stops the HTTP server and the background worker concurrently under
// the one ctx (the shared limit) and returns the process exit code: 0 only when
// both stopped in time, 1 otherwise. A failed HTTP shutdown falls back to Close.
// The caller closes the database pool after it returns.
func shutdown(ctx context.Context, server httpServer, worker backgroundWorker, logger *slog.Logger) int {
	var httpErr, workerErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		httpErr = server.Shutdown(ctx)
	}()
	go func() {
		defer wg.Done()
		workerErr = worker.Shutdown(ctx)
	}()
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
	if workerErr != nil {
		// Fixed message: the error text is not logged.
		logger.Error("scheduled publisher did not stop in time")
		code = 1
	} else {
		logger.Info("scheduled publisher stopped")
	}
	return code
}
