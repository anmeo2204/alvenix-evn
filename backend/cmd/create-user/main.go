package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-core/backend/internal/config"
	"golang-core/backend/internal/modules/identity"
	identitypg "golang-core/backend/internal/modules/identity/postgres"
	"golang-core/backend/internal/platform/database"
	"golang-core/backend/internal/shared/apperror"
	"golang.org/x/term"
)

func main() { os.Exit(run()) }
func run() int {
	flags := flag.NewFlagSet("create-user", flag.ContinueOnError)
	email := flags.String("email", "", "Email of the active user to create")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return 1
	}
	if *email == "" || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Usage: create-user -email <email> (password is prompted, never passed as an argument)")
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 1
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		slog.Error("an interactive terminal is required for hidden password entry")
		return 1
	}
	fmt.Fprint(os.Stderr, "Password: ")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		slog.Error("could not read password")
		return 1
	}
	defer clear(password)
	if !identity.ValidPassword(string(password)) {
		slog.Error("password must contain at least 15 characters and at most 128 UTF-8 bytes")
		return 1
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	confirm, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		slog.Error("could not read password confirmation")
		return 1
	}
	defer clear(confirm)
	if !bytes.Equal(password, confirm) {
		slog.Error("password confirmation does not match")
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
	service := identity.NewService(identitypg.New(pool), cfg.SessionTTL)
	opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err = service.CreateUser(opCtx, *email, string(password))
	if err != nil {
		message := "user creation failed"
		var appErr *apperror.Error
		if errors.As(err, &appErr) && (appErr.Kind == apperror.Conflict || appErr.Kind == apperror.Validation) {
			message = appErr.PublicMessage
		}
		slog.Error(message)
		return 1
	}
	slog.Info("active user created; no roles assigned")
	return 0
}
