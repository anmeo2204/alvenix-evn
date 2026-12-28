package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/identity"
	"golang.org/x/crypto/argon2"
)

// Opt-in only; a disposable schema in a dedicated test DB, never migration Down.
func TestPostgresIntegration(t *testing.T) {
	connection := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	cfg, err := pgxpool.ParseConfig(connection)
	if err != nil {
		t.Fatal("invalid test database configuration (details hidden)")
	}
	local := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	if cfg.ConnConfig.Database != "golang_core_test" || !local(cfg.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test, never dev/production")
	}
	for _, f := range cfg.ConnConfig.Fallbacks {
		if !local(f.Host) {
			t.Fatal("non-local fallback refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("test pool failed")
	}
	defer admin.Close()
	if err = admin.Ping(ctx); err != nil {
		t.Fatal("test database connection failed (details hidden)")
	}

	var actualDB, server, client, account, sessionAccount string
	var actualPort int
	var canCreate, recovery, readOnly bool
	if err = admin.QueryRow(ctx, `SELECT current_database(),host(inet_server_addr()),host(inet_client_addr()),inet_server_port(),current_user,session_user,has_database_privilege(current_user,current_database(),'CREATE'),pg_is_in_recovery(),current_setting('transaction_read_only')='on'`).Scan(&actualDB, &server, &client, &actualPort, &account, &sessionAccount, &canCreate, &recovery, &readOnly); err != nil {
		t.Fatal("cannot verify actual test connection (details hidden)")
	}
	if actualDB != "golang_core_test" || !local(server) || !local(client) || actualPort != int(cfg.ConnConfig.Port) || account != cfg.ConnConfig.User || sessionAccount != account || !canCreate || recovery || readOnly {
		t.Fatal("actual test connection identity or schema rights refused")
	}
	schema := pgx.Identifier{"identity_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("test schema creation failed")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	}()
	scoped := cfg.Copy()
	scoped.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, scoped)
	if err != nil {
		t.Fatal("scoped test pool failed")
	}
	defer pool.Close()
	content, err := os.ReadFile("../../../../migrations/20261109000100_identity.sql")
	if err != nil {
		t.Fatal("cannot read identity migration")
	}
	up, _, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("missing Down annotation")
	}
	if _, err = pool.Exec(ctx, strings.Replace(up, "-- +goose Up", "", 1)); err != nil {
		t.Fatal("migration Up failed (details hidden)")
	}
	rawGeneration, err := os.ReadFile("../../../../migrations/20261125000100_auth_generation.sql")
	if err != nil {
		t.Fatal(err)
	}
	generationUp, _, _ := strings.Cut(string(rawGeneration), "-- +goose Down")
	if _, err = pool.Exec(ctx, generationUp); err != nil {
		t.Fatal("generation migration failed")
	}
	rawName, err := os.ReadFile("../../../../migrations/20261206000100_user_display_name.sql")
	if err != nil {
		t.Fatal(err)
	}
	nameUp, _, _ := strings.Cut(string(rawName), "-- +goose Down")
	if _, err = pool.Exec(ctx, nameUp); err != nil {
		t.Fatal("display name migration failed")
	}
	rawAvatar, err := os.ReadFile("../../../../migrations/20261206000200_user_avatars.sql")
	if err != nil {
		t.Fatal(err)
	}
	avatarUp, _, _ := strings.Cut(string(rawAvatar), "-- +goose Down")
	if _, err = pool.Exec(ctx, avatarUp); err != nil {
		t.Fatal("avatar migration failed")
	}
	repo := New(pool)
	service := identity.NewService(repo, time.Hour)
	password := rand.Text()
	user, err := service.CreateUser(ctx, " Integration@Example.test ", password)
	if err != nil {
		t.Fatal("create user failed")
	}
	if user.Email != "integration@example.test" {
		t.Fatal("normalization failed")
	}
	if _, err = service.CreateUser(ctx, "INTEGRATION@example.test", password); err == nil {
		t.Fatal("duplicate email accepted")
	}
	if _, err = pool.Exec(ctx, `UPDATE users SET email=$1 WHERE id=$2`, "UPPER@example.test", user.ID); err == nil {
		t.Fatal("database accepted non-normalized email")
	}
	first, raw, err := service.Login(ctx, user.Email, password, "")
	if err != nil {
		t.Fatal("login failed")
	}
	principal, err := service.Authenticate(ctx, raw)
	if err != nil || principal.User != user {
		t.Fatal("session lookup failed")
	}
	var persisted []byte
	if err = pool.QueryRow(ctx, `SELECT token_hash FROM sessions WHERE user_id=$1`, user.ID).Scan(&persisted); err != nil || len(persisted) != 32 || string(persisted) == raw {
		t.Fatal("invalid persisted token hash")
	}
	second, newRaw, err := service.Login(ctx, user.Email, password, raw)
	if err != nil {
		t.Fatal("rotation failed")
	}
	if _, err = repo.SessionByHash(ctx, first.TokenHash); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal("old session still valid")
	}
	if _, err = pool.Exec(ctx, `UPDATE users SET active=false,updated_at=now() WHERE id=$1`, user.ID); err != nil {
		t.Fatal("inactive update failed")
	}
	if _, err = service.Authenticate(ctx, newRaw); err == nil {
		t.Fatal("inactive user authenticated")
	}
	if _, _, err = service.Login(ctx, user.Email, password, ""); err == nil {
		t.Fatal("inactive login accepted")
	}
	if _, err = pool.Exec(ctx, `UPDATE users SET active=true,updated_at=now() WHERE id=$1`, user.ID); err != nil {
		t.Fatal("active update failed")
	}
	if _, err = pool.Exec(ctx, `UPDATE sessions SET created_at=now()-interval '2 hours',expires_at=now()-interval '1 hour' WHERE token_hash=$1`, second.TokenHash[:]); err != nil {
		t.Fatal("expiry setup failed")
	}
	if _, err = service.Authenticate(ctx, newRaw); err == nil {
		t.Fatal("expired session authenticated")
	}
	if n, err := service.CleanupSessions(ctx); err != nil || n != 1 {
		t.Fatal("cleanup failed")
	}
	_, raw, err = service.Login(ctx, user.Email, password, "")
	if err != nil {
		t.Fatal("login before logout failed")
	}
	principal, err = service.Authenticate(ctx, raw)
	if err != nil {
		t.Fatal("lookup before logout failed")
	}
	if err = service.Logout(ctx, principal); err != nil {
		t.Fatal("logout failed")
	}
	if _, err = service.Authenticate(ctx, raw); err == nil {
		t.Fatal("session survived logout")
	}
	// Rehash on login: an old-parameter hash is upgraded without touching
	// auth_generation, and the write is conditional on the old hash.
	salt := []byte("0123456789abcdef")
	legacy := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(password), salt, 1, 8192, 1, 32)))
	if _, err = pool.Exec(ctx, `UPDATE users SET password_hash=$1 WHERE id=$2`, legacy, user.ID); err != nil {
		t.Fatal("legacy hash setup failed")
	}
	var generation int64
	if err = pool.QueryRow(ctx, `SELECT auth_generation FROM users WHERE id=$1`, user.ID).Scan(&generation); err != nil {
		t.Fatal(err)
	}
	if _, _, err = service.Login(ctx, user.Email, password, ""); err != nil {
		t.Fatal("legacy login failed")
	}
	var stored string
	var generationAfter int64
	if err = pool.QueryRow(ctx, `SELECT password_hash,auth_generation FROM users WHERE id=$1`, user.ID).Scan(&stored, &generationAfter); err != nil {
		t.Fatal(err)
	}
	if stored == legacy || identity.NeedsRehash(stored) || generationAfter != generation {
		t.Fatal("hash not upgraded or auth_generation changed")
	}
	if err = repo.UpdatePasswordHash(ctx, user.ID, legacy, "stale-write"); err != nil {
		t.Fatal(err)
	}
	var unchanged string
	if err = pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, user.ID).Scan(&unchanged); err != nil || unchanged != stored {
		t.Fatal("stale old hash overwrote a newer password")
	}
	// Self-service password change keeps the caller's session, ends the others and bumps the generation.
	_, keepRaw, err := service.Login(ctx, user.Email, password, "")
	if err != nil {
		t.Fatal("login for password change failed")
	}
	_, otherRaw, err := service.Login(ctx, user.Email, password, "")
	if err != nil {
		t.Fatal("second login failed")
	}
	keep, err := service.Authenticate(ctx, keepRaw)
	if err != nil {
		t.Fatal(err)
	}
	next := rand.Text()
	if err = service.ChangePassword(ctx, keep, password, next); err != nil {
		t.Fatal("password change failed")
	}
	if _, err = service.Authenticate(ctx, keepRaw); err != nil {
		t.Fatal("current session ended by its own password change")
	}
	if _, err = service.Authenticate(ctx, otherRaw); err == nil {
		t.Fatal("other session survived a password change")
	}
	if _, _, err = service.Login(ctx, user.Email, password, ""); err == nil {
		t.Fatal("old password still accepted")
	}
	if _, _, err = service.Login(ctx, user.Email, next, ""); err != nil {
		t.Fatal("new password rejected")
	}
	var bumped int64
	if err = pool.QueryRow(ctx, `SELECT auth_generation FROM users WHERE id=$1`, user.ID).Scan(&bumped); err != nil || bumped != generation+1 {
		t.Fatal("auth_generation not bumped by password change")
	}
	if updated, err := service.UpdateProfile(ctx, keep, "Test Name"); err != nil || updated.DisplayName != "Test Name" {
		t.Fatal("display name update failed")
	}
	if session, err := repo.SessionByHash(ctx, keep.SessionHash); err != nil || session.User.DisplayName != "Test Name" {
		t.Fatal("display name not persisted")
	}
	var pngBytes bytes.Buffer
	if err = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err = service.SetAvatar(ctx, keep, pngBytes.Bytes()); err != nil {
		t.Fatal("avatar upload failed")
	}
	stored1, err := service.Avatar(ctx, user.ID)
	if err != nil || stored1.MIME != "image/png" || !bytes.Equal(stored1.Data, pngBytes.Bytes()) || stored1.Version == 0 {
		t.Fatal("avatar not stored")
	}
	if session, err := repo.SessionByHash(ctx, keep.SessionHash); err != nil || session.User.AvatarVersion != stored1.Version {
		t.Fatal("avatar version missing from the session user")
	}
	if err = service.DeleteAvatar(ctx, keep); err != nil {
		t.Fatal("avatar delete failed")
	}
	if _, err = service.Avatar(ctx, user.ID); err == nil {
		t.Fatal("avatar survived delete")
	}
}
