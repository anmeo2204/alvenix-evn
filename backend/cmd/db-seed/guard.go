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
// database name must match the project contract for that environment and every
// host must be loopback or a unix socket. These are checks on the URL, not
// proof: a local port can still be a tunnel or proxy to a remote server, so
// checkServer repeats the name and address checks on the live connection.
// Messages never include the connection string.
// contractDatabase is the database each environment may seed (README: local
// golang_core_dev for development, dedicated golang_core_test for test).
var contractDatabase = map[string]string{"development": "golang_core_dev", "test": "golang_core_test"}

func guardEnvironment(lookup func(string) (string, bool), databaseURL string) error {
	env, set := lookup("APP_ENV")
	if !set || (env != "development" && env != "test") {
		return errors.New("db-seed requires APP_ENV=development or APP_ENV=test")
	}
	cfg, err := pgconn.ParseConfig(databaseURL)
	if err != nil {
		return errors.New("db-seed cannot validate DATABASE_URL")
	}
	if cfg.Database != contractDatabase[env] {
		return errors.New("db-seed database name does not match the " + env + " contract")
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

// checkServer validates what the server reports about the open connection.
// serverAddr is empty for a unix socket. A tunnel that terminates on the
// database host itself still reports loopback, so this cannot prove the server
// is not remote.
func checkServer(env, database, serverAddr string) error {
	if database != contractDatabase[env] {
		return errors.New("db-seed connected to an unexpected database")
	}
	if serverAddr != "" && !localHost(serverAddr) {
		return errors.New("db-seed connected to a non-local server")
	}
	return nil
}
