package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-core/backend/internal/config"
	"golang-core/backend/internal/modules/identity"
	identitypg "golang-core/backend/internal/modules/identity/postgres"
	"golang-core/backend/internal/platform/database"
)

func main() { os.Exit(run()) }
func run() int {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg)
	if err != nil {
		slog.Error("database startup failed", "error", err)
		return 1
	}
	defer pool.Close()
	service := identity.NewService(identitypg.New(pool), cfg.SessionTTL)
	opCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	count, err := service.CleanupSessions(opCtx)
	if err != nil {
		slog.Error("session cleanup failed")
		return 1
	}
	slog.Info("expired sessions removed", "count", count)
	return 0
}
