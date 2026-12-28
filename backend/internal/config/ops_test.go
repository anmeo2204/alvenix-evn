package config

import (
	"reflect"
	"testing"
	"time"
)

func TestOpsDefaults(t *testing.T) {
	validEnvironment(t)
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("PUBLIC_RATE_LIMIT", "120")
	t.Setenv("SESSION_CLEANUP_INTERVAL", "1h")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 0 || c.PublicRateLimit != 120 || c.SessionCleanupInterval != time.Hour {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestOpsValid(t *testing.T) {
	validEnvironment(t)
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.0/8, 192.0.2.1 ,2001:db8::/32")
	t.Setenv("PUBLIC_RATE_LIMIT", "0")
	t.Setenv("SESSION_CLEANUP_INTERVAL", "0")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.TrustedProxies, []string{"10.0.0.0/8", "192.0.2.1", "2001:db8::/32"}) || c.PublicRateLimit != 0 || c.SessionCleanupInterval != 0 {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestOpsInvalidFailsStartup(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"TRUSTED_PROXIES", "not-an-ip"}, {"TRUSTED_PROXIES", "10.0.0.0/33"}, {"TRUSTED_PROXIES", "10.0.0.1,bad"},
		{"PUBLIC_RATE_LIMIT", "-1"}, {"PUBLIC_RATE_LIMIT", "abc"}, {"PUBLIC_RATE_LIMIT", ""},
		{"SESSION_CLEANUP_INTERVAL", "30s"}, {"SESSION_CLEANUP_INTERVAL", "-1h"}, {"SESSION_CLEANUP_INTERVAL", "soon"},
	} {
		validEnvironment(t)
		t.Setenv(tc.key, tc.value)
		if _, err := Load(); err == nil {
			t.Errorf("%s=%q accepted", tc.key, tc.value)
		}
	}
}
