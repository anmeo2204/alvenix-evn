package identity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/shared/apperror"
	"golang.org/x/crypto/argon2"
)

type memoryRepo struct {
	user      UserRecord
	sessions  map[[32]byte]Session
	failure   error
	lastEmail string
	hashErr   error // returned by UpdatePasswordHash
}

func (r *memoryRepo) CreateUser(ctx context.Context, u UserRecord) error {
	if r.failure != nil {
		return r.failure
	}
	if r.user.Email == u.Email {
		return ErrEmailExists
	}
	r.user = u
	return nil
}
func (r *memoryRepo) UserByEmail(ctx context.Context, email string) (UserRecord, error) {
	r.lastEmail = email
	if r.failure != nil {
		return UserRecord{}, r.failure
	}
	if r.user.Email != email {
		return UserRecord{}, ErrNotFound
	}
	return r.user, nil
}
func (r *memoryRepo) ReplaceSession(ctx context.Context, s *Session, old *[32]byte) error {
	if r.failure != nil {
		return r.failure
	}
	if old != nil {
		delete(r.sessions, *old)
	}
	r.sessions[s.TokenHash] = *s
	return nil
}
func (r *memoryRepo) SessionByHash(ctx context.Context, h [32]byte) (Session, error) {
	if r.failure != nil {
		return Session{}, r.failure
	}
	s, ok := r.sessions[h]
	if !ok {
		return s, ErrNotFound
	}
	s.Active = r.user.Active
	return s, nil
}
func (r *memoryRepo) DeleteSession(ctx context.Context, h [32]byte) error {
	if r.failure != nil {
		return r.failure
	}
	delete(r.sessions, h)
	return nil
}
func (r *memoryRepo) CleanupSessions(ctx context.Context) (int64, error) { return 1, r.failure }

func requireKind(t *testing.T, err error, kind apperror.Kind) {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != kind {
		t.Fatalf("expected %s, got %T", kind, err)
	}
}
func TestPassword(t *testing.T) {
	password := "A long password 🔐 123"
	first, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := HashPassword(password)
	if first == second || !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(first, password) {
		t.Fatal("invalid salted PHC hash")
	}
	for _, tc := range []struct {
		password string
		match    bool
	}{{password, true}, {"incorrect password", false}, {strings.Repeat("x", 129), false}} {
		match, err := VerifyPassword(first, tc.password)
		if err != nil || match != tc.match {
			t.Fatal("password verification mismatch")
		}
	}
	for _, hash := range []string{"raw-password", "$argon2id$v=19$m=999999999,t=2,p=1$abc$abc", "$argon2id$v=19$m=19456,t=0,p=1$abc$abc"} {
		if _, err := VerifyPassword(hash, password); err == nil {
			t.Fatal("invalid hash accepted")
		}
	}
	for _, password := range []string{"short", strings.Repeat("x", 129), string([]byte{0xff})} {
		if _, err := HashPassword(password); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
}
func TestUserAndSessionLifecycle(t *testing.T) {
	repo := &memoryRepo{sessions: make(map[[32]byte]Session)}
	service := NewService(repo, 24*time.Hour)
	now := time.Now().UTC().Truncate(time.Second)
	service.now = func() time.Time { return now }
	password := "a safe test-only password"
	user, err := service.CreateUser(context.Background(), "  USER@Example.COM \t", password)
	if err != nil || user.Email != "user@example.com" || !repo.user.Active || repo.user.PasswordHash == password {
		t.Fatal("user creation failed")
	}
	_, err = service.CreateUser(context.Background(), user.Email, password)
	requireKind(t, err, apperror.Conflict)
	_, err = service.CreateUser(context.Background(), "bad email", password)
	requireKind(t, err, apperror.Validation)
	session, raw, err := service.Login(context.Background(), " USER@EXAMPLE.COM ", password, "")
	if err != nil || len(raw) != 43 || len(session.CSRFToken) != 43 || session.CSRFToken == raw || session.TokenHash != sha256.Sum256([]byte(raw)) || session.ExpiresAt.Sub(session.CreatedAt) != 24*time.Hour {
		t.Fatal("session creation failed")
	}
	if _, ok := repo.sessions[session.TokenHash]; !ok {
		t.Fatal("session hash not saved")
	}
	principal, err := service.Authenticate(context.Background(), raw)
	if err != nil || principal.User != user {
		t.Fatal("authentication failed")
	}
	ctx := WithPrincipal(context.Background(), principal)
	if got, ok := PrincipalFromContext(ctx); !ok || got.User != user {
		t.Fatal("principal missing")
	}
	_, newRaw, err := service.Login(context.Background(), user.Email, password, raw)
	if err != nil || newRaw == raw {
		t.Fatal("session rotation failed")
	}
	_, err = service.Authenticate(context.Background(), raw)
	requireKind(t, err, apperror.Unauthorized)
	principal, err = service.Authenticate(context.Background(), newRaw)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Logout(context.Background(), principal); err != nil {
		t.Fatal(err)
	}
	_, err = service.Authenticate(context.Background(), newRaw)
	requireKind(t, err, apperror.Unauthorized)
	_, expiring, err := service.Login(context.Background(), user.Email, password, "")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	_, err = service.Authenticate(context.Background(), expiring)
	requireKind(t, err, apperror.Unauthorized)
	if n, err := service.CleanupSessions(context.Background()); err != nil || n != 1 {
		t.Fatal("cleanup failed")
	}
}
func TestRejectedLoginAndDatabaseFailure(t *testing.T) {
	hash, _ := HashPassword("a safe test-only password")
	repo := &memoryRepo{user: UserRecord{User: User{ID: "user", Email: "user@example.com"}, PasswordHash: hash, Active: true}, sessions: make(map[[32]byte]Session)}
	service := NewService(repo, time.Hour)
	var expected string
	for _, tc := range []struct {
		email, password string
		active          bool
	}{
		{"missing@example.com", "a safe test-only password", true},
		{"user@example.com", "incorrect password", true},
		{"user@example.com", "a safe test-only password", false},
	} {
		repo.user.Active = tc.active
		_, _, err := service.Login(context.Background(), tc.email, tc.password, "")
		requireKind(t, err, apperror.Unauthorized)
		var appErr *apperror.Error
		errors.As(err, &appErr)
		if expected != "" && expected != appErr.PublicMessage {
			t.Fatal("credential failure reveals account state")
		}
		expected = appErr.PublicMessage
	}
	if ok, err := VerifyPassword(service.dummyHash, "a safe test-only password"); err != nil || ok {
		t.Fatal("dummy hash missing")
	}
	repo.failure = errors.New("password=secret SQL")
	_, _, err := service.Login(context.Background(), repo.user.Email, "test", "")
	requireKind(t, err, apperror.Internal)
	_, err = service.Authenticate(context.Background(), randomToken())
	requireKind(t, err, apperror.Internal)
	if strings.Contains(err.Error(), "secret") {
		t.Fatal("internal error leaked")
	}
	repo.failure = nil
	repo.user.Active = false
	_, err = service.Authenticate(context.Background(), "invalid")
	requireKind(t, err, apperror.Unauthorized)
}

func TestHashConcurrencyRespectsContext(t *testing.T) {
	service := NewService(&memoryRepo{}, time.Hour)
	for range cap(service.hashSlots) {
		service.hashSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := service.Login(ctx, "user@example.com", "test-password", "")
	requireKind(t, err, apperror.Internal)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("hash work must respect request cancellation")
	}
	for range cap(service.hashSlots) {
		<-service.hashSlots
	}
}

type generationMismatchRepo struct {
	*memoryRepo
	captured int64
}

func (r *generationMismatchRepo) ReplaceSession(_ context.Context, s *Session, _ *[32]byte) error {
	r.captured = s.AuthGeneration
	return ErrNotFound
}
func TestLoginCapturesGenerationBeforeVerificationAndSanitizesFenceFailure(t *testing.T) {
	hash, err := HashPassword("a long password for generation")
	if err != nil {
		t.Fatal(err)
	}
	r := &generationMismatchRepo{memoryRepo: &memoryRepo{user: UserRecord{User: User{ID: "user", Email: "user@example.test"}, Active: true, PasswordHash: hash, AuthGeneration: 17}, sessions: map[[32]byte]Session{}}}
	_, raw, err := NewService(r, time.Hour).Login(context.Background(), r.user.Email, "a long password for generation", "")
	requireKind(t, err, apperror.Unauthorized)
	if raw != "" || r.captured != 17 || len(r.sessions) != 0 {
		t.Fatal("generation fence contract broken")
	}
}

func (r *memoryRepo) UpdatePasswordHash(_ context.Context, _, old, new string) error {
	if r.hashErr != nil {
		return r.hashErr
	}
	if r.user.PasswordHash == old {
		r.user.PasswordHash = new
	}
	return nil
}

// legacyHash makes a valid hash with parameters that differ from the current ones.
func legacyHash(t *testing.T, password string) string {
	t.Helper()
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(password), salt, 1, 8*1024, 1, 32)
	return fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func TestNeedsRehash(t *testing.T) {
	current, _ := HashPassword("correct horse battery")
	if NeedsRehash(current) {
		t.Fatal("current hash flagged")
	}
	if !NeedsRehash(legacyHash(t, "correct horse battery")) {
		t.Fatal("old parameters not flagged")
	}
	for _, bad := range []string{"", "garbage", "$argon2id$v=18$m=1,t=1,p=1$x$y"} {
		if NeedsRehash(bad) {
			t.Fatalf("corrupt hash %q flagged", bad)
		}
	}
}

func rehashFixture(t *testing.T, password string, active bool) (*Service, *memoryRepo, string) {
	t.Helper()
	old := legacyHash(t, password)
	repo := &memoryRepo{user: UserRecord{User: User{ID: "u1", Email: "a@example.test"}, PasswordHash: old, Active: active}, sessions: map[[32]byte]Session{}}
	return NewService(repo, time.Hour), repo, old
}

const rehashPassword = "correct horse battery"

func TestLoginUpgradesOldHash(t *testing.T) {
	svc, repo, old := rehashFixture(t, rehashPassword, true)
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err != nil {
		t.Fatal(err)
	}
	if repo.user.PasswordHash == old || NeedsRehash(repo.user.PasswordHash) {
		t.Fatal("hash not upgraded")
	}
	// The next login works with the new hash and writes nothing.
	upgraded := repo.user.PasswordHash
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err != nil || repo.user.PasswordHash != upgraded {
		t.Fatalf("second login: %v, hash changed=%v", err, repo.user.PasswordHash != upgraded)
	}
}

func TestLoginKeepsCurrentHash(t *testing.T) {
	current, _ := HashPassword(rehashPassword)
	repo := &memoryRepo{user: UserRecord{User: User{ID: "u1", Email: "a@example.test"}, PasswordHash: current, Active: true}, sessions: map[[32]byte]Session{}, hashErr: errors.New("must not be called")}
	svc := NewService(repo, time.Hour)
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err != nil {
		t.Fatalf("a current hash must not be rewritten: %v", err)
	}
}

func TestLoginSucceedsWhenRehashWriteFails(t *testing.T) {
	svc, repo, old := rehashFixture(t, rehashPassword, true)
	repo.hashErr = errors.New("db down")
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err != nil {
		t.Fatal(err)
	}
	if repo.user.PasswordHash != old {
		t.Fatal("hash changed despite failed write")
	}
}

func TestNoRehashOnFailedLogin(t *testing.T) {
	svc, repo, old := rehashFixture(t, rehashPassword, true)
	repo.hashErr = errors.New("must not be called")
	if _, _, err := svc.Login(context.Background(), "a@example.test", "wrong password here", ""); err == nil {
		t.Fatal("wrong password accepted")
	}
	svc, repo, old = rehashFixture(t, rehashPassword, false)
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err == nil || repo.user.PasswordHash != old {
		t.Fatal("inactive user must neither log in nor be rehashed")
	}
	svc, repo, _ = rehashFixture(t, rehashPassword, true)
	repo.user.PasswordHash = "$argon2id$v=19$m=1,t=1,p=1$bad$bad"
	if _, _, err := svc.Login(context.Background(), "a@example.test", rehashPassword, ""); err == nil || repo.user.PasswordHash != "$argon2id$v=19$m=1,t=1,p=1$bad$bad" {
		t.Fatal("corrupt hash must fail and stay")
	}
}

func (r *memoryRepo) ChangePassword(_ context.Context, _, old, new string, _ [32]byte) error {
	if r.user.PasswordHash != old {
		return ErrNotFound
	}
	r.user.PasswordHash = new
	return nil
}

func TestChangePassword(t *testing.T) {
	current, _ := HashPassword(rehashPassword)
	repo := &memoryRepo{user: UserRecord{User: User{ID: "u1", Email: "a@example.test"}, PasswordHash: current, Active: true}, sessions: map[[32]byte]Session{}}
	svc := NewService(repo, time.Hour)
	p := Principal{User: repo.user.User}
	ctx := context.Background()

	requireKind(t, svc.ChangePassword(ctx, p, "wrong password", "a new password 1"), apperror.Validation)
	requireKind(t, svc.ChangePassword(ctx, p, rehashPassword, "short"), apperror.Validation)
	requireKind(t, svc.ChangePassword(ctx, p, rehashPassword, rehashPassword), apperror.Validation)
	if repo.user.PasswordHash != current {
		t.Fatal("rejected change altered the hash")
	}
	if err := svc.ChangePassword(ctx, p, rehashPassword, "a new password 1"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword(repo.user.PasswordHash, "a new password 1"); !ok {
		t.Fatal("new password not stored")
	}
	repo.user.Active = false
	requireKind(t, svc.ChangePassword(ctx, p, "a new password 1", "another password 2"), apperror.Unauthorized)
}

func (r *memoryRepo) UpdateDisplayName(_ context.Context, _, name string) error {
	r.user.DisplayName = name
	return nil
}

func TestUpdateProfile(t *testing.T) {
	repo := &memoryRepo{user: UserRecord{User: User{ID: "u1", Email: "a@example.test"}, Active: true}, sessions: map[[32]byte]Session{}}
	svc := NewService(repo, time.Hour)
	p := Principal{User: repo.user.User}
	for _, bad := range []string{strings.Repeat("x", 101), "line\nbreak", string([]byte{0xff})} {
		requireKind(t, func() error { _, err := svc.UpdateProfile(context.Background(), p, bad); return err }(), apperror.Validation)
	}
	user, err := svc.UpdateProfile(context.Background(), p, "  Nguyễn Văn A  ")
	if err != nil || user.DisplayName != "Nguyễn Văn A" || repo.user.DisplayName != "Nguyễn Văn A" {
		t.Fatalf("got %+v, %v", user, err)
	}
	if user, err = svc.UpdateProfile(context.Background(), p, "   "); err != nil || user.DisplayName != "" {
		t.Fatalf("clearing the name: %+v, %v", user, err)
	}
}

func (r *memoryRepo) SetAvatar(context.Context, string, string, []byte) error { return nil }
func (r *memoryRepo) DeleteAvatar(context.Context, string) error              { return nil }
func (r *memoryRepo) Avatar(context.Context, string) (Avatar, error) {
	return Avatar{}, ErrNotFound
}

func TestSetAvatarRejectsNonImages(t *testing.T) {
	repo := &memoryRepo{user: UserRecord{User: User{ID: "u1", Email: "a@example.test"}, Active: true}, sessions: map[[32]byte]Session{}}
	svc := NewService(repo, time.Hour)
	p := Principal{User: repo.user.User}
	var ok bytes.Buffer
	_ = png.Encode(&ok, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	var huge bytes.Buffer
	_ = png.Encode(&huge, image.NewRGBA(image.Rect(0, 0, 4097, 1)))
	for name, data := range map[string][]byte{"empty": nil, "text": []byte("<svg onload=alert(1)>"), "huge": huge.Bytes(), "truncated": ok.Bytes()[:20]} {
		if err := svc.SetAvatar(context.Background(), p, data); err == nil {
			t.Fatalf("%s accepted", name)
		} else {
			requireKind(t, err, apperror.Validation)
		}
	}
	if err := svc.SetAvatar(context.Background(), p, ok.Bytes()); err != nil {
		t.Fatal(err)
	}
}
