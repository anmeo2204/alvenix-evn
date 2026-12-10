package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang-core/backend/internal/modules/media"
)

// QA-only opt-in. Uses only Up SQL in a disposable schema of the existing
// dedicated local test DB, never creates a database or runs migration Down.
func TestIntentRepositoryIntegration(t *testing.T) {
	connection := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	cfg, e := pgxpool.ParseConfig(connection)
	if e != nil {
		t.Fatal("invalid test database configuration (details hidden)")
	}
	local := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	if cfg.ConnConfig.Database != "golang_core_test" || !local(cfg.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test, never dev/production")
	}
	for _, f := range cfg.ConnConfig.Fallbacks {
		if !local(f.Host) {
			t.Fatal("non-local fallback refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	admin, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal("test pool failed")
	}
	defer admin.Close()
	if e = admin.Ping(ctx); e != nil {
		t.Fatal("test database connection failed (details hidden)")
	}
	schema := pgx.Identifier{"media_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal("test schema creation failed")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	}()
	scoped := cfg.Copy()
	scoped.ConnConfig.RuntimeParams["search_path"] = schema
	scoped.MaxConns = 4
	pool, e := pgxpool.NewWithConfig(ctx, scoped)
	if e != nil {
		t.Fatal("scoped test pool failed")
	}
	defer pool.Close()
	paths, e := filepath.Glob("../../../../migrations/*.sql")
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range paths {
		raw, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		up = strings.TrimPrefix(up, "-- +goose Up")
		if _, e = pool.Exec(ctx, up); e != nil {
			t.Fatalf("migration Up failed: %s", filepath.Base(p))
		}
	}
	t.Run("image worker", func(t *testing.T) { imageWorkerIntegration(t, ctx, pool) })
	t.Run("lifecycle", func(t *testing.T) { lifecycleIntegration(t, ctx, pool) })
	t.Run("purge now", func(t *testing.T) { purgeNowIntegration(t, ctx, pool) })
	repo := New(pool)
	id := "00000000-0000-4000-8000-000000000001"
	in := media.Intent{ID: id, Backend: "local", Key: id, Name: "x.txt", State: "pending", Deadline: time.Now().Add(-time.Hour)}
	if e = repo.Create(ctx, in); e != nil {
		t.Fatal("intent creation failed")
	}
	writer, e := repo.Claim(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Close(ctx)
	if _, e = repo.Claim(ctx, id); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("recovery acquired active upload lock")
	}
	ids, e := repo.Expired(ctx, time.Now(), 1)
	if e != nil || len(ids) != 1 {
		t.Fatal("committed intent not durable/visible")
	}
	m := media.Media{ID: id, Backend: "local", Key: id, Name: "x.txt", MIME: "text/plain", Bytes: 5, Checksum: strings.Repeat("a", 64), Kind: "document", CreatedAt: time.Now().UTC()}
	if e = writer.Complete(ctx, m); e != nil {
		t.Fatal("final transaction failed")
	}
	check, e := repo.Claim(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	ready, e := check.Ready(ctx)
	if e != nil || !ready || check.Intent().State != "complete" {
		t.Fatal("final transaction was not atomic")
	}
	_ = check.Close(ctx)
	// Simulate stale intent state/ambiguous acknowledgement. Durable Media still
	// takes precedence and Retry reconciles it to complete without deleting data.
	if _, e = pool.Exec(ctx, `UPDATE media_upload_intents SET state='pending' WHERE media_id=$1`, id); e != nil {
		t.Fatal(e)
	}
	check, e = repo.Claim(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	ready, e = check.Ready(ctx)
	if e != nil || !ready {
		t.Fatal("committed Media not found")
	}
	if e = check.Retry(ctx, time.Now().Add(time.Hour)); e != nil {
		t.Fatal(e)
	}
	_ = check.Close(ctx)
	second := "00000000-0000-4000-8000-000000000002"
	in.ID = second
	in.Key = second
	if e = repo.Create(ctx, in); e != nil {
		t.Fatal(e)
	}
	failed, e := repo.Claim(ctx, second)
	if e != nil {
		t.Fatal(e)
	}
	m.ID = second
	m.Key = second
	m.MIME = ""
	if e = failed.Complete(ctx, m); e == nil {
		t.Fatal("weakened verified-field constraint")
	}
	_ = failed.Close(ctx)
	check, e = repo.Claim(ctx, second)
	if e != nil {
		t.Fatal(e)
	}
	defer check.Close(ctx)
	ready, e = check.Ready(ctx)
	if e != nil || ready || check.Intent().State != "pending" {
		t.Fatal("failed finalization was not rolled back")
	}
}
