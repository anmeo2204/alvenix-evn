// Command permission-sync registers the permissions that every module declares
// (rbac.Catalog) in the permissions table, and can regenerate the admin's
// permissions.ts from the same catalog. It never touches roles or user_roles.
// It is run deliberately by a developer; the API never runs it.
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

const usage = "Usage: permission-sync [-ts <path to admin permissions.ts>]\n" +
	"  registers every module's permissions in the database (adds missing, never deletes)\n" +
	"  -ts rewrites the generated block of that file from the same catalog\n"

const (
	tsBegin = "// <generated:permissions>"
	tsEnd   = "// </generated:permissions>"
)

// renderTS replaces the block between the markers with the catalog.
func renderTS(src string, defs []rbac.PermissionDef) (string, error) {
	i, j := strings.Index(src, tsBegin), strings.Index(src, tsEnd)
	if i < 0 || j < i {
		return "", errors.New("generated markers not found in the TypeScript file")
	}
	var b strings.Builder
	b.WriteString(tsBegin + "\nexport const permissionCatalog = [\n")
	for _, d := range defs {
		fmt.Fprintf(&b, "    '%s',\n", d.Name)
	}
	b.WriteString("] as const\n")
	return src[:i] + b.String() + src[j:], nil
}

func parseArgs(args []string, stderr io.Writer) (tsPath string, ok bool) {
	flags := flag.NewFlagSet("permission-sync", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	ts := flags.String("ts", "", "Path of the admin permissions.ts to regenerate")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		flags.Usage()
		return "", false
	}
	return *ts, true
}

func main() { os.Exit(run()) }

func run() int {
	tsPath, ok := parseArgs(os.Args[1:], os.Stderr)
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
	opCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := rbac.NewService(rbacpg.New(pool)).SyncPermissions(opCtx)
	if err != nil {
		slog.Error("permission sync failed; nothing was committed")
		return 1
	}
	fmt.Printf("added %d: %s\n", len(res.Added), strings.Join(res.Added, ", "))
	if len(res.Orphaned) > 0 {
		fmt.Printf("in database but declared by no module (kept): %s\n", strings.Join(res.Orphaned, ", "))
	}
	if tsPath == "" {
		return 0
	}
	src, err := os.ReadFile(tsPath)
	if err != nil {
		slog.Error("read TypeScript file", "error", err)
		return 1
	}
	out, err := renderTS(string(src), rbac.Catalog())
	if err != nil {
		slog.Error("render TypeScript", "error", err)
		return 1
	}
	if out != string(src) {
		if err := os.WriteFile(tsPath, []byte(out), 0o644); err != nil {
			slog.Error("write TypeScript file", "error", err)
			return 1
		}
		fmt.Println("rewrote", tsPath)
	}
	return 0
}
