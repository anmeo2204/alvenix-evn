package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Media struct {
	Default, LocalRoot, SpoolRoot, S3Endpoint, S3Region, S3Bucket, S3AccessKey, S3SecretKey string
	S3Enabled                                                                               bool
}

// LoadMedia is separate so identity-only CLIs need no storage configuration.
func LoadMedia() (Media, error) {
	c := Media{Default: value("MEDIA_DEFAULT_BACKEND", "local"), LocalRoot: value("MEDIA_LOCAL_ROOT", "./var/media/originals"), SpoolRoot: value("MEDIA_SPOOL_ROOT", "./var/media/spool"), S3Endpoint: os.Getenv("MEDIA_S3_ENDPOINT"), S3Region: value("MEDIA_S3_REGION", "us-east-1"), S3Bucket: os.Getenv("MEDIA_S3_BUCKET"), S3AccessKey: os.Getenv("MEDIA_S3_ACCESS_KEY_ID"), S3SecretKey: os.Getenv("MEDIA_S3_SECRET_ACCESS_KEY")}
	if c.Default != "local" && c.Default != "s3" {
		return Media{}, fmt.Errorf("MEDIA_DEFAULT_BACKEND must be local or s3")
	}
	if strings.TrimSpace(c.LocalRoot) == "" || strings.TrimSpace(c.SpoolRoot) == "" {
		return Media{}, fmt.Errorf("MEDIA_LOCAL_ROOT and MEDIA_SPOOL_ROOT are required for both defaults")
	}
	local, e := filepath.Abs(c.LocalRoot)
	if e != nil {
		return Media{}, fmt.Errorf("invalid MEDIA_LOCAL_ROOT")
	}
	spool, e := filepath.Abs(c.SpoolRoot)
	if e != nil {
		return Media{}, fmt.Errorf("invalid MEDIA_SPOOL_ROOT")
	}
	if local == spool {
		return Media{}, fmt.Errorf("MEDIA_LOCAL_ROOT and MEDIA_SPOOL_ROOT must differ")
	}
	c.S3Enabled = c.Default == "s3" || c.S3Endpoint != "" || c.S3Bucket != "" || c.S3AccessKey != "" || c.S3SecretKey != ""
	if c.S3Enabled {
		u, e := url.Parse(c.S3Endpoint)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || u.Scheme != "https" && u.Scheme != "http" {
			return Media{}, fmt.Errorf("MEDIA_S3_ENDPOINT must be an http(s) origin without credentials")
		}
		if value("APP_ENV", "development") == "production" && u.Scheme != "https" {
			return Media{}, fmt.Errorf("production MEDIA_S3_ENDPOINT requires HTTPS")
		}
		if strings.TrimSpace(c.S3Bucket) == "" || strings.TrimSpace(c.S3Region) == "" || c.S3AccessKey == "" || c.S3SecretKey == "" {
			return Media{}, fmt.Errorf("MEDIA_S3_BUCKET, MEDIA_S3_REGION, MEDIA_S3_ACCESS_KEY_ID and MEDIA_S3_SECRET_ACCESS_KEY are required when S3 is enabled")
		}
	}
	return c, nil
}
