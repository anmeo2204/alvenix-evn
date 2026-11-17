// Command rbac-bootstrap synchronizes the RBAC permission catalog and system
// roles and can grant the system admin role to one existing active user. It
// is run deliberately by an operator; the API never runs it.
package main

import (
	"context"
	"errors"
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
	"golang-core/backend/internal/modules/rbac"
	rbacpg "golang-core/backend/internal/modules/rbac/postgres"
	"golang-core/backend/internal/platform/database"
)

const usage = "Usage: rbac-bootstrap [-admin-email <email>]\n" +
	"  without -admin-email: sync permissions and system roles only; no user gets a role\n" +
	"  with -admin-email: also grant the admin role to that active user (one transaction)\n"

type options struct {
	adminEmail string
	grantAdmin bool
}

// parseArgs accepts -admin-email and --admin-email. It reports false after
// printing usage to stderr for unknown flags, extra arguments or an empty value.
func parseArgs(args []string, stderr io.Writer) (options, bool) {
	flags := flag.NewFlagSet("rbac-bootstrap", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	email := flags.String("admin-email", "", "Email of the active user who receives the admin role")
	if err := flags.Parse(args); err != nil {
		return options{}, false
	}
	given := false
	flags.Visit(func(f *flag.Flag) { given = given || f.Name == "admin-email" })
	if flags.NArg() != 0 || (given && strings.TrimSpace(*email) == "") {
		flags.Usage()
		return options{}, false
	}
	return options{adminEmail: *email, grantAdmin: given}, true
}

func main() { os.Exit(run()) }

// run returns after its deferred pool cleanup; main applies the exit code.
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg)
	if err != nil {
		slog.Error("database startup failed", "error", err)
		return 1
	}
	defer pool.Close()
	service := rbac.NewService(rbacpg.New(pool))
	opCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if opts.grantAdmin {
		err = service.SyncAndGrantAdmin(opCtx, opts.adminEmail)
	} else {
		err = service.Sync(opCtx)
	}
	switch {
	case err == nil:
	case errors.Is(err, rbac.ErrUserNotFound):
		slog.Error("no user has the given admin email; nothing was committed")
		return 1
	case errors.Is(err, rbac.ErrUserInactive):
		slog.Error("the user with the given admin email is inactive; nothing was committed")
		return 1
	case errors.Is(err, rbac.ErrReservedRoleName):
		// The error text holds only the reserved system role name.
		slog.Error("a non-system role uses a reserved system role name; nothing was committed", "error", err)
		return 1
	default:
		slog.Error("rbac bootstrap failed; nothing was committed")
		return 1
	}
	if opts.grantAdmin {
		slog.Info("rbac catalog and system roles synchronized; admin role granted to the given user")
	} else {
		slog.Info("rbac catalog and system roles synchronized; no roles assigned to users")
	}
	return 0
}
