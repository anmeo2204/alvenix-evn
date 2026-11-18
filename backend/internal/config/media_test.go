package config

import (
	"strings"
	"testing"
)

func mediaEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"MEDIA_S3_ENDPOINT", "MEDIA_S3_BUCKET", "MEDIA_S3_ACCESS_KEY_ID", "MEDIA_S3_SECRET_ACCESS_KEY"} {
		t.Setenv(k, "")
	}
	t.Setenv("MEDIA_DEFAULT_BACKEND", "local")
	t.Setenv("MEDIA_LOCAL_ROOT", t.TempDir())
	t.Setenv("MEDIA_SPOOL_ROOT", t.TempDir())
	t.Setenv("APP_ENV", "test")
}
func TestMediaLocalWithoutSecrets(t *testing.T) {
	mediaEnv(t)
	c, e := LoadMedia()
	if e != nil || c.S3Enabled || c.Default != "local" {
		t.Fatalf("local requires S3: %v", e)
	}
}
func TestMediaS3ValidationAndDualBackend(t *testing.T) {
	mediaEnv(t)
	t.Setenv("MEDIA_DEFAULT_BACKEND", "s3")
	if _, e := LoadMedia(); e == nil {
		t.Fatal("missing S3 allowed")
	}
	t.Setenv("MEDIA_S3_ENDPOINT", "http://127.0.0.1:9000")
	t.Setenv("MEDIA_S3_BUCKET", "private-bucket")
	t.Setenv("MEDIA_S3_ACCESS_KEY_ID", "fixture-access")
	t.Setenv("MEDIA_S3_SECRET_ACCESS_KEY", "fixture-secret")
	c, e := LoadMedia()
	if e != nil || !c.S3Enabled || c.LocalRoot == "" {
		t.Fatalf("dual backend: %v", e)
	}
	t.Setenv("MEDIA_LOCAL_ROOT", "")
	if _, e = LoadMedia(); e == nil {
		t.Fatal("disabled old Local")
	}
	t.Setenv("MEDIA_LOCAL_ROOT", t.TempDir())
	t.Setenv("MEDIA_S3_ENDPOINT", "https://fixture-access:fixture-secret@example.test")
	_, e = LoadMedia()
	if e == nil || strings.Contains(e.Error(), "fixture-secret") {
		t.Fatal("unsafe endpoint validation")
	}
	t.Setenv("MEDIA_S3_ENDPOINT", "http://example.test")
	t.Setenv("APP_ENV", "production")
	if _, e = LoadMedia(); e == nil {
		t.Fatal("insecure production endpoint")
	}
}
