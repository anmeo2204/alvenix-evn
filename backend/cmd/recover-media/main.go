// recover-media performs a bounded manual reconciliation pass; never scans buckets.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-core/backend/internal/config"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/local"
	mediapg "golang-core/backend/internal/modules/media/postgres"
	"golang-core/backend/internal/modules/media/s3store"
	"golang-core/backend/internal/platform/database"
)

func main() { os.Exit(run()) }
func run() int {
	limit := flag.Int("limit", 100, "maximum expired intents (1..1000)")
	auditOffset := flag.Int("audit-offset", 0, "offset for bounded live/purged object audit")
	flag.Parse()
	if *limit < 1 || *limit > 1000 || *auditOffset < 0 {
		slog.Error("invalid recovery limit")
		return 1
	}
	cfg, e := config.Load()
	if e != nil {
		slog.Error("invalid configuration", "error", e)
		return 1
	}
	storage, e := config.LoadMedia()
	if e != nil {
		slog.Error("invalid storage configuration", "error", e)
		return 1
	}
	localStore, e := local.New(storage.LocalRoot)
	if e != nil {
		slog.Error("local storage startup failed")
		return 1
	}
	defer localStore.Close()
	stores := media.Registry{"local": localStore}
	if storage.S3Enabled {
		stores["s3"] = s3store.New(storage.S3Endpoint, storage.S3Region, storage.S3Bucket, storage.S3AccessKey, storage.S3SecretKey)
	}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, 5*time.Minute)
	defer cancel()
	pool, e := database.Open(ctx, cfg)
	if e != nil {
		slog.Error("database startup failed")
		return 1
	}
	defer pool.Close()
	service, e := media.NewService(mediapg.New(pool), stores, storage.Default, storage.SpoolRoot)
	if e != nil {
		slog.Error("media startup failed")
		return 1
	}
	defer service.Close()
	n, e := service.Recover(ctx, *limit)
	library := media.NewLibrary(mediapg.New(pool), stores)
	purged, purgeErr := library.Purge(ctx, *limit)
	orphans, orphanErr := media.ReconcileVariants(ctx, mediapg.New(pool), stores, *limit)
	checked, auditErr := media.Audit(ctx, mediapg.New(pool), stores, *limit, *auditOffset)
	if e != nil || purgeErr != nil || orphanErr != nil || auditErr != nil {
		slog.Error("media recovery incomplete", "intents", n, "purged", purged, "variants", orphans, "audited", checked)
		return 1
	}
	slog.Info("media recovery complete", "intents", n, "purged", purged, "variants", orphans, "audited", checked)
	return 0
}
