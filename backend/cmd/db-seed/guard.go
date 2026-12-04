package main

import (
	"errors"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// guardEnvironment refuses to seed unless the target is positively identified
// as local. APP_ENV must be set explicitly (config.Load defaults a missing
// value to development, which would let an unconfigured shell reach any
// database) and must be development or test. APP_ENV is only a label, so the
// database host must also be loopback or a unix socket. Messages never include
// the connection string.
func guardEnvironment(lookup func(string) (string, bool), databaseURL string) error {
	env, set := lookup("APP_ENV")
	if !set || (env != "development" && env != "test") {
		return errors.New("db-seed requires APP_ENV=development or APP_ENV=test")
	}
	cfg, err := pgconn.ParseConfig(databaseURL)
	if err != nil {
		return errors.New("db-seed cannot validate DATABASE_URL")
	}
	hosts := []string{cfg.Host}
	for _, f := range cfg.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if !localHost(h) {
			return errors.New("db-seed only runs against a local database host")
		}
	}
	return nil
}

func localHost(h string) bool {
	if strings.HasPrefix(h, "/") || h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
