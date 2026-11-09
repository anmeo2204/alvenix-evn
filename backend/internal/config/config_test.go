package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	validEnvironment(t)
	for _, key := range []string{"APP_ENV", "HTTP_ADDR", "LOG_LEVEL", "DB_MAX_CONNS", "DB_MIN_CONNS", "DB_CONNECT_TIMEOUT", "DB_HEALTH_TIMEOUT", "DB_MAX_CONN_LIFETIME", "DB_MAX_CONN_IDLE_TIME", "APP_ORIGIN", "SESSION_TTL", "SESSION_COOKIE_SECURE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AppEnv != "development" || c.HTTPAddr != "127.0.0.1:8080" || c.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.DBMaxConns != 10 || c.DBMinConns != 0 || c.DBConnectTimeout != 5*time.Second || c.DBHealthTimeout != 2*time.Second || c.DBMaxConnLifetime != time.Hour || c.DBMaxConnIdleTime != 30*time.Minute {
		t.Fatal("unexpected database defaults")
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"APP_ENV", "staging"}, {"APP_ENV", ""}, {"HTTP_ADDR", "localhost"},
		{"HTTP_ADDR", "localhost:0"}, {"HTTP_ADDR", "localhost:65536"},
		{"HTTP_ADDR", "localhost:http"}, {"HTTP_ADDR", ""},
		{"LOG_LEVEL", "trace"}, {"LOG_LEVEL", ""},
		{"DATABASE_URL", ""}, {"DATABASE_URL", "   "}, {"DATABASE_URL", "https://localhost/db"},
		{"DATABASE_URL", "postgres://user:secret-value@%xx/db"},
		{"DB_MAX_CONNS", "0"}, {"DB_MAX_CONNS", "-1"}, {"DB_MAX_CONNS", "2147483648"},
		{"DB_MAX_CONNS", "abc"}, {"DB_MIN_CONNS", "-1"}, {"DB_MIN_CONNS", "11"},
		{"DB_CONNECT_TIMEOUT", "0s"}, {"DB_HEALTH_TIMEOUT", "-1s"},
		{"DB_MAX_CONN_LIFETIME", "nope"}, {"DB_MAX_CONN_IDLE_TIME", ""},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			validEnvironment(t)
			t.Setenv("HTTP_ADDR", "127.0.0.1:8080")
			t.Setenv("LOG_LEVEL", "info")
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("expected error naming %s, got %v", tc.key, err)
			}
			if strings.Contains(err.Error(), "secret-value") {
				t.Fatal("configuration error leaked credential")
			}
		})
	}
}

func TestValidConfig(t *testing.T) {
	for _, env := range []string{"development", "test", "production"} {
		t.Run(env, func(t *testing.T) {
			validEnvironment(t)
			t.Setenv("APP_ENV", env)
			t.Setenv("HTTP_ADDR", "[::1]:8081")
			t.Setenv("LOG_LEVEL", "debug")
			c, err := Load()
			if err != nil || c.AppEnv != env || c.LogLevel != slog.LevelDebug {
				t.Fatalf("config=%+v error=%v", c, err)
			}
		})
	}
}

func validEnvironment(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"APP_ENV": "development", "HTTP_ADDR": "127.0.0.1:8080", "LOG_LEVEL": "info",
		"DATABASE_URL": "postgres://localhost/golang_core_test",
		"APP_ORIGIN":   "https://example.test", "SESSION_TTL": "24h", "SESSION_COOKIE_SECURE": "true",
		"DB_MAX_CONNS": "10", "DB_MIN_CONNS": "0", "DB_CONNECT_TIMEOUT": "5s",
		"DB_HEALTH_TIMEOUT": "2s", "DB_MAX_CONN_LIFETIME": "1h", "DB_MAX_CONN_IDLE_TIME": "30m",
	} {
		t.Setenv(key, value)
	}
}

func TestMissingDatabaseURL(t *testing.T) {
	validEnvironment(t)
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatal("expected required DATABASE_URL error")
	}
}

func TestDatabaseOverrides(t *testing.T) {
	validEnvironment(t)
	t.Setenv("DB_MAX_CONNS", "3")
	t.Setenv("DB_MIN_CONNS", "3")
	t.Setenv("DB_CONNECT_TIMEOUT", "500ms")
	t.Setenv("DB_HEALTH_TIMEOUT", "100ms")
	t.Setenv("DB_MAX_CONN_LIFETIME", "2h")
	t.Setenv("DB_MAX_CONN_IDLE_TIME", "5m")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.DBMaxConns != 3 || c.DBMinConns != 3 || c.DBConnectTimeout != 500*time.Millisecond || c.DBHealthTimeout != 100*time.Millisecond || c.DBMaxConnLifetime != 2*time.Hour || c.DBMaxConnIdleTime != 5*time.Minute {
		t.Fatal("database overrides were not applied")
	}
}
