package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeServer struct {
	mu          sync.Mutex
	shutdownErr error
	closeErr    error
	closed      int
	gotDeadline time.Time
	hasDeadline bool
	block       <-chan struct{} // Shutdown waits for it or for ctx
}

func (f *fakeServer) Shutdown(ctx context.Context) error {
	f.mu.Lock()
	f.gotDeadline, f.hasDeadline = ctx.Deadline()
	f.mu.Unlock()
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.shutdownErr
}

func (f *fakeServer) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return f.closeErr
}

type fakeWorker struct {
	mu          sync.Mutex
	err         error
	gotDeadline time.Time
	hasDeadline bool
	calls       int
	block       <-chan struct{}
}

func (f *fakeWorker) Shutdown(ctx context.Context) error {
	f.mu.Lock()
	f.calls++
	f.gotDeadline, f.hasDeadline = ctx.Deadline()
	f.mu.Unlock()
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

func testLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestShutdownExitCodes(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name       string
		server     *fakeServer
		worker     *fakeWorker
		want       int
		wantClosed int
	}{
		{"both succeed", &fakeServer{}, &fakeWorker{}, 0, 0},
		{"http shutdown fails", &fakeServer{shutdownErr: boom}, &fakeWorker{}, 1, 1},
		{"http fails and close fails", &fakeServer{shutdownErr: boom, closeErr: boom}, &fakeWorker{}, 1, 1},
		{"worker fails", &fakeServer{}, &fakeWorker{err: boom}, 1, 0},
		{"both fail", &fakeServer{shutdownErr: boom}, &fakeWorker{err: boom}, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logger, _ := testLogger()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if got := shutdown(ctx, tc.server, logger, backgroundWorker{"publisher", tc.worker}); got != tc.want {
				t.Fatalf("exit code %d, want %d", got, tc.want)
			}
			if tc.server.closed != tc.wantClosed || tc.worker.calls != 1 {
				t.Fatalf("Close calls %d (want %d), worker Shutdown calls %d (want 1)", tc.server.closed, tc.wantClosed, tc.worker.calls)
			}
		})
	}
}

func TestShutdownSharesOneContextAndRunsBothConcurrently(t *testing.T) {
	// Each Shutdown waits for the other to have started; run one after the other
	// and the test would hit its own deadline.
	serverStarted, workerStarted := make(chan struct{}), make(chan struct{})
	server := &fakeServer{block: workerStarted}
	worker := &fakeWorker{block: serverStarted}
	go func() {
		for {
			server.mu.Lock()
			s := server.hasDeadline
			server.mu.Unlock()
			worker.mu.Lock()
			w := worker.hasDeadline
			worker.mu.Unlock()
			if s && w {
				close(serverStarted)
				close(workerStarted)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	logger, _ := testLogger()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if got := shutdown(ctx, server, logger, backgroundWorker{"publisher", worker}); got != 0 {
		t.Fatalf("exit code %d, want 0", got)
	}
	want, _ := ctx.Deadline()
	if !server.gotDeadline.Equal(want) || !worker.gotDeadline.Equal(want) {
		t.Fatalf("deadlines %v and %v, want the one shared %v", server.gotDeadline, worker.gotDeadline, want)
	}
}

func TestShutdownReturnsOneWhenWorkerIsUnfinishedAtDeadline(t *testing.T) {
	never := make(chan struct{})
	logger, buf := testLogger()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	begin := time.Now()
	got := shutdown(ctx, &fakeServer{}, logger, backgroundWorker{"publisher", &fakeWorker{block: never}})
	if got != 1 {
		t.Fatalf("exit code %d, want 1", got)
	}
	if time.Since(begin) > 2*time.Second {
		t.Fatalf("shutdown took %s, it must end with its context", time.Since(begin))
	}
	if !strings.Contains(buf.String(), "background worker did not stop in time") || !strings.Contains(buf.String(), "worker=publisher") {
		t.Fatalf("missing fixed worker message: %s", buf.String())
	}
}

func TestShutdownReturnsOneWhenHTTPIsUnfinishedAtDeadline(t *testing.T) {
	never := make(chan struct{})
	server := &fakeServer{block: never}
	logger, _ := testLogger()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if got := shutdown(ctx, server, logger, backgroundWorker{"publisher", &fakeWorker{}}); got != 1 {
		t.Fatalf("exit code %d, want 1", got)
	}
	if server.closed != 1 {
		t.Fatalf("Close calls %d, want the fallback once", server.closed)
	}
}

func TestShutdownWorkerFailureLogDoesNotIncludeErrorText(t *testing.T) {
	logger, buf := testLogger()
	worker := &fakeWorker{err: errors.New("SELECT password FROM users")}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if got := shutdown(ctx, &fakeServer{}, logger, backgroundWorker{"publisher", worker}); got != 1 {
		t.Fatalf("exit code %d, want 1", got)
	}
	if strings.Contains(buf.String(), "SELECT") || strings.Contains(buf.String(), "password") {
		t.Fatalf("log leaks the worker error: %s", buf.String())
	}
}

func TestShutdownSharesDeadlineWithAllWorkers(t *testing.T) {
	logger, _ := testLogger()
	publisher := &fakeWorker{}
	images := &fakeWorker{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if code := shutdown(ctx, &fakeServer{}, logger, backgroundWorker{"publisher", publisher}, backgroundWorker{"images", images}); code != 0 {
		t.Fatal(code)
	}
	want, _ := ctx.Deadline()
	if images.calls != 1 || publisher.calls != 1 || !images.hasDeadline || images.gotDeadline != want || publisher.gotDeadline != want {
		t.Fatal("workers did not share shutdown deadline")
	}
}

func TestShutdownStopsEveryWorkerAndNamesTheFailed(t *testing.T) {
	logger, buf := testLogger()
	ok1, bad, ok2 := &fakeWorker{}, &fakeWorker{err: errors.New("x")}, &fakeWorker{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	code := shutdown(ctx, &fakeServer{}, logger, backgroundWorker{"a", ok1}, backgroundWorker{"session cleaner", bad}, backgroundWorker{"b", ok2})
	if code != 1 || ok1.calls != 1 || bad.calls != 1 || ok2.calls != 1 {
		t.Fatalf("code %d, calls %d/%d/%d", code, ok1.calls, bad.calls, ok2.calls)
	}
	if !strings.Contains(buf.String(), `worker="session cleaner"`) || strings.Count(buf.String(), "did not stop in time") != 1 {
		t.Fatalf("log: %s", buf.String())
	}
}
