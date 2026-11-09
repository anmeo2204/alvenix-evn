package config

import (
	"os"
	"testing"
	"time"
)

func TestIdentityConfiguration(t *testing.T) {
	for _, tc := range []struct {
		env, origin, secure, ttl string
		valid                    bool
	}{
		{"development", "http://127.0.0.1:8080", "false", "24h", true},
		{"production", "https://app.example.test", "true", "24h", true},
		{"production", "https://app.example.test", "false", "24h", false},
		{"production", "http://app.example.test", "true", "24h", false},
		{"development", "https://app.example.test/path", "false", "24h", false},
		{"development", "https://app.example.test?x=1", "false", "24h", false},
		{"development", "https://user:pass@app.example.test", "false", "24h", false},
		{"development", "https://app.example.test:99999", "false", "24h", false},
		{"development", "https://app.example.test", "bad", "24h", false},
		{"development", "https://app.example.test", "false", "0s", false},
		{"development", "https://app.example.test", "false", "1ms", false},
		{"development", "https://app.example.test", "false", "721h", false},
	} {
		t.Run(tc.env+tc.origin+tc.secure+tc.ttl, func(t *testing.T) {
			validEnvironment(t)
			t.Setenv("APP_ENV", tc.env)
			t.Setenv("APP_ORIGIN", tc.origin)
			t.Setenv("SESSION_COOKIE_SECURE", tc.secure)
			t.Setenv("SESSION_TTL", tc.ttl)
			_, err := Load()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	validEnvironment(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_ORIGIN", "https://app.example.test")
	os.Unsetenv("SESSION_COOKIE_SECURE")
	cfg, err := Load()
	if err != nil || !cfg.SessionCookieSecure || cfg.SessionTTL != 24*time.Hour {
		t.Fatal("production secure defaults failed")
	}
}
