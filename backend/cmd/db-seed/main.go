// Command db-seed inserts local seed data. It is the php artisan db:seed step.
// Goose migrations stay schema-only and never call this command.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang-core/backend/internal/config"
	"golang-core/backend/internal/platform/database"
	"golang-core/backend/seeders"
)

const usage = "Usage: db-seed [-class <name>] | db-seed -wipe\n" +
	"  without -class: run DatabaseSeeder (RoleSeeder, then UserSeeder)\n" +
	"  with -class: run DatabaseSeeder, UserSeeder or RoleSeeder\n" +
	"  -wipe: drop and recreate the public schema (all data and the goose version table), seed nothing\n"

type options struct {
	class string
	wipe  bool
}

// parseArgs accepts -class and --class. It reports false after printing usage
// for an unknown flag, an extra argument or an empty class name.
func parseArgs(args []string, stderr io.Writer) (options, bool) {
	flags := flag.NewFlagSet("db-seed", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	class := flags.String("class", "", "Seeder class name; default runs DatabaseSeeder")
	wipe := flags.Bool("wipe", false, "Drop and recreate the public schema instead of seeding")
	if err := flags.Parse(args); err != nil {
		return options{}, false
	}
	given := false
	flags.Visit(func(f *flag.Flag) { given = given || f.Name == "class" })
	if flags.NArg() != 0 || (given && strings.TrimSpace(*class) == "") || (given && *wipe) {
		flags.Usage()
		return options{}, false
	}
	name := strings.TrimSpace(*class)
	if _, err := seeders.ByName(name); err != nil {
		flags.Usage()
		return options{}, false
	}
	return options{class: name, wipe: *wipe}, true
}

func main() { os.Exit(run()) }

func run() int {
	opts, ok := parseArgs(os.Args[1:], os.Stderr)
	if !ok {
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 1
	}
	if err := guardEnvironment(os.LookupEnv, cfg.DatabaseURL); err != nil {
		slog.Error(err.Error())
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg)
	if err != nil {
		slog.Error("database startup failed", "error", err)
		return 1
	}
	defer pool.Close()
	var dbName string
	var serverAddr *string
	if err := pool.QueryRow(ctx, `SELECT current_database(), host(inet_server_addr())`).Scan(&dbName, &serverAddr); err != nil {
		slog.Error("cannot verify database identity")
		return 1
	}
	appEnv, _ := os.LookupEnv("APP_ENV")
	addr := ""
	if serverAddr != nil {
		addr = *serverAddr
	}
	if err := checkServer(appEnv, dbName, addr); err != nil {
		slog.Error(err.Error())
		return 1
	}
	if opts.wipe {
		// Same guards as seeding: development/test, loopback, the contract database name.
		if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
			slog.Error("wipe failed", "error", err)
			return 1
		}
		slog.Info("public schema recreated; run goose up next", "database", dbName)
		return 0
	}
	seed, err := seeders.ByName(opts.class)
	if err != nil {
		slog.Error("unknown seeder")
		return 1
	}
	opCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := pool.Begin(opCtx)
	if err != nil {
		slog.Error("seeder failed to start a transaction")
		return 1
	}
	defer tx.Rollback(context.WithoutCancel(opCtx))
	if err := seed(opCtx, tx); err != nil {
		slog.Error("seeder failed; nothing was committed")
		return 1
	}
	if err := tx.Commit(opCtx); err != nil {
		slog.Error("seeder failed to commit")
		return 1
	}
	class := opts.class
	if class == "" {
		class = seeders.DatabaseSeeder
	}
	slog.Info("seeder finished", "class", class)
	return 0
}
