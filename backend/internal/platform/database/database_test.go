package database

import (
	"context"
	"strings"
	"testing"

	"golang-core/backend/internal/config"
)

func TestInvalidConnectionSettingsDoNotLeakSecrets(t *testing.T) {
	pool, err := Open(context.Background(), config.Config{DatabaseURL: "postgres://user:secret-value@localhost/db?pool_max_conns=invalid"})
	if pool != nil {
		pool.Close()
		t.Fatal("expected no pool")
	}
	if err == nil || strings.Contains(err.Error(), "secret-value") || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("unexpected sanitized error: %v", err)
	}
}
