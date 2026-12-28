package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv              string
	HTTPAddr            string
	LogLevel            slog.Level
	DatabaseURL         string
	DBMaxConns          int32
	DBMinConns          int32
	DBConnectTimeout    time.Duration
	DBHealthTimeout     time.Duration
	DBMaxConnLifetime   time.Duration
	DBMaxConnIdleTime   time.Duration
	AppOrigin           string
	SessionTTL          time.Duration
	SessionCookieSecure bool
	// TrustedProxies are the IPs/CIDRs whose X-Forwarded-For is believed.
	TrustedProxies []string
	// PublicRateLimit is GET/HEAD requests per minute per IP on /public/*; 0 disables.
	PublicRateLimit int
	// SessionCleanupInterval is the period of the in-process session cleanup; 0 disables.
	SessionCleanupInterval time.Duration
}

// Load reads only process environment variables; it does not load .env files.
func Load() (Config, error) {
	c := Config{AppEnv: value("APP_ENV", "development"), HTTPAddr: value("HTTP_ADDR", "127.0.0.1:8080")}
	switch c.AppEnv {
	case "development", "test", "production":
	default:
		return Config{}, fmt.Errorf("APP_ENV must be development, test, or production")
	}
	_, port, err := net.SplitHostPort(c.HTTPAddr)
	if err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR must be host:port (IPv6: [address]:port)")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("HTTP_ADDR port must be an integer from 1 to 65535")
	}
	switch value("LOG_LEVEL", "info") {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "info":
		c.LogLevel = slog.LevelInfo
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		return Config{}, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}

	c.DatabaseURL = os.Getenv("DATABASE_URL")
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" {
		return Config{}, fmt.Errorf("DATABASE_URL must be a valid postgres:// or postgresql:// URL with a host")
	}
	for _, setting := range []struct {
		key, fallback string
		target        *int32
		minimum       int64
	}{
		{"DB_MAX_CONNS", "10", &c.DBMaxConns, 1},
		{"DB_MIN_CONNS", "0", &c.DBMinConns, 0},
	} {
		n, err := strconv.ParseInt(value(setting.key, setting.fallback), 10, 32)
		if err != nil || n < setting.minimum {
			return Config{}, fmt.Errorf("%s must be an integer between %d and 2147483647", setting.key, setting.minimum)
		}
		*setting.target = int32(n)
	}
	if c.DBMinConns > c.DBMaxConns {
		return Config{}, fmt.Errorf("DB_MIN_CONNS must not exceed DB_MAX_CONNS")
	}
	for _, setting := range []struct {
		key, fallback string
		target        *time.Duration
	}{
		{"DB_CONNECT_TIMEOUT", "5s", &c.DBConnectTimeout},
		{"DB_HEALTH_TIMEOUT", "2s", &c.DBHealthTimeout},
		{"DB_MAX_CONN_LIFETIME", "1h", &c.DBMaxConnLifetime},
		{"DB_MAX_CONN_IDLE_TIME", "30m", &c.DBMaxConnIdleTime},
	} {
		duration, err := time.ParseDuration(value(setting.key, setting.fallback))
		if err != nil || duration <= 0 {
			return Config{}, fmt.Errorf("%s must be a positive duration (for example 5s)", setting.key)
		}
		*setting.target = duration
	}
	c.AppOrigin = value("APP_ORIGIN", "http://127.0.0.1:8080")
	origin, err := url.Parse(c.AppOrigin)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || (origin.Scheme != "http" && origin.Scheme != "https") {
		return Config{}, fmt.Errorf("APP_ORIGIN must be an http(s) origin without path, query, credentials or fragment")
	}
	if port := origin.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return Config{}, fmt.Errorf("APP_ORIGIN has an invalid port")
		}
	}
	c.SessionCookieSecure = c.AppEnv == "production"
	if raw, ok := os.LookupEnv("SESSION_COOKIE_SECURE"); ok {
		secure, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("SESSION_COOKIE_SECURE must be a boolean")
		}
		c.SessionCookieSecure = secure
	}
	if c.AppEnv == "production" && (!c.SessionCookieSecure || origin.Scheme != "https") {
		return Config{}, fmt.Errorf("production requires SESSION_COOKIE_SECURE=true and an HTTPS APP_ORIGIN")
	}
	c.SessionTTL, err = time.ParseDuration(value("SESSION_TTL", "24h"))
	if err != nil || c.SessionTTL < time.Second || c.SessionTTL > 30*24*time.Hour || c.SessionTTL%time.Second != 0 {
		return Config{}, fmt.Errorf("SESSION_TTL must be whole seconds between 1s and 720h")
	}
	for _, entry := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(entry); err != nil && net.ParseIP(entry) == nil {
			return Config{}, fmt.Errorf("TRUSTED_PROXIES must be a comma-separated list of IPs or CIDRs")
		}
		c.TrustedProxies = append(c.TrustedProxies, entry)
	}
	c.PublicRateLimit, err = strconv.Atoi(value("PUBLIC_RATE_LIMIT", "120"))
	if err != nil || c.PublicRateLimit < 0 || c.PublicRateLimit > 1000000 {
		return Config{}, fmt.Errorf("PUBLIC_RATE_LIMIT must be an integer from 0 to 1000000 (0 disables)")
	}
	c.SessionCleanupInterval, err = time.ParseDuration(value("SESSION_CLEANUP_INTERVAL", "1h"))
	if err != nil || (c.SessionCleanupInterval != 0 && c.SessionCleanupInterval < time.Minute) {
		return Config{}, fmt.Errorf("SESSION_CLEANUP_INTERVAL must be 0 (disabled) or a duration of at least 1m")
	}

	return c, nil
}

func value(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}
