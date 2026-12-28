package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang-core/backend/internal/shared/apperror"
)

type Service struct {
	repo      Repository
	ttl       time.Duration
	dummyHash string
	now       func() time.Time
	hashSlots chan struct{}
}

func NewService(repo Repository, ttl time.Duration) *Service {
	dummy, _ := HashPassword(randomToken())
	return &Service{repo: repo, ttl: ttl, dummyHash: dummy, now: time.Now, hashSlots: make(chan struct{}, 4)}
}

func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
func validEmail(email string) bool {
	if len(email) == 0 || len(email) > 254 {
		return false
	}
	for _, c := range email {
		if c < 33 || c > 126 {
			return false
		}
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Name == "" && addr.Address == email
}

func (s *Service) CreateUser(ctx context.Context, email, password string) (User, error) {
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return User{}, apperror.New(apperror.Validation, "Invalid email address", nil)
	}
	if !ValidPassword(password) {
		return User{}, apperror.New(apperror.Validation, "Password must contain at least 8 characters and at most 128 UTF-8 bytes", nil)
	}
	if err := s.acquireHashSlot(ctx); err != nil {
		return User{}, internal(err)
	}
	defer func() { <-s.hashSlots }()
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, internal(err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	id[6] = (id[6] & 15) | 64
	id[8] = (id[8] & 63) | 128
	text := hex.EncodeToString(id)
	user := User{ID: text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:], Email: email}
	err = s.repo.CreateUser(ctx, UserRecord{User: user, PasswordHash: hash, Active: true})
	if errors.Is(err, ErrEmailExists) {
		return User{}, apperror.New(apperror.Conflict, "Email already exists", nil)
	}
	if err != nil {
		return User{}, internal(err)
	}
	return user, nil
}

// Login returns the raw token solely for the HTTP cookie; it is never persisted.
func (s *Service) Login(ctx context.Context, email, password, oldToken string) (Session, string, error) {
	if err := s.acquireHashSlot(ctx); err != nil {
		return Session{}, "", internal(err)
	}
	defer func() { <-s.hashSlots }()
	email = NormalizeEmail(email)
	var record UserRecord
	var err error
	if validEmail(email) {
		record, err = s.repo.UserByEmail(ctx, email)
	} else {
		err = ErrNotFound
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Session{}, "", internal(err)
	}
	hash := record.PasswordHash
	missing := errors.Is(err, ErrNotFound)
	if missing {
		hash = s.dummyHash
	}
	candidate := password
	invalidLength := len(password) > 128 || !utf8.ValidString(password)
	if invalidLength {
		candidate = "invalid oversized password"
	}
	match, verifyErr := VerifyPassword(hash, candidate)
	if verifyErr != nil {
		_, _ = VerifyPassword(s.dummyHash, candidate)
		return Session{}, "", internal(verifyErr)
	}
	if missing || !match || !record.Active || invalidLength {
		return Session{}, "", unauthorized()
	}
	now := s.now().UTC().Truncate(time.Second)
	token := randomToken()
	session := Session{AuthGeneration: record.AuthGeneration, TokenHash: sha256.Sum256([]byte(token)), User: record.User, Active: true, CreatedAt: now, ExpiresAt: now.Add(s.ttl), CSRFToken: randomToken()}
	var previous *[32]byte
	if h, ok := tokenHash(oldToken); ok {
		previous = &h
	}
	if err := s.repo.ReplaceSession(ctx, &session, previous); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Session{}, "", unauthorized()
		}
		return Session{}, "", internal(err)
	}
	s.rehash(ctx, record, password)
	return session, token, nil
}

// rehash upgrades a verified password hash made with old parameters. It runs
// inside Login's hash slot and never fails the login.
func (s *Service) rehash(ctx context.Context, record UserRecord, password string) {
	if !NeedsRehash(record.PasswordHash) {
		return
	}
	// Not HashPassword: a legacy password may predate the length policy.
	upgraded, err := hashPassword(password)
	if err == nil {
		err = s.repo.UpdatePasswordHash(ctx, record.ID, record.PasswordHash, upgraded)
	}
	if err != nil {
		slog.Warn("password hash upgrade failed") // fixed text, no error details
	}
}

// UpdateProfile sets the caller's own display name (trimmed, up to 100 characters, no control characters).
func (s *Service) UpdateProfile(ctx context.Context, p Principal, displayName string) (User, error) {
	name := strings.TrimSpace(displayName)
	if utf8.RuneCountInString(name) > 100 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return User{}, apperror.New(apperror.Validation, "Display name must be at most 100 characters without control characters", nil)
	}
	err := s.repo.UpdateDisplayName(ctx, p.User.ID, name)
	if errors.Is(err, ErrNotFound) {
		return User{}, unauthorized()
	}
	if err != nil {
		return User{}, internal(err)
	}
	user := p.User
	user.DisplayName = name
	return user, nil
}

// ChangePassword lets the signed-in user replace their own password. Other sessions end;
// the caller's session stays. A wrong current password is a validation error, not 401,
// so the client does not mistake it for an expired session.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next string) error {
	if !ValidPassword(next) {
		return apperror.New(apperror.Validation, "Password must contain at least 8 characters and at most 128 UTF-8 bytes", nil)
	}
	if next == current {
		return apperror.New(apperror.Validation, "New password must differ from the current password", nil)
	}
	if err := s.acquireHashSlot(ctx); err != nil {
		return internal(err)
	}
	defer func() { <-s.hashSlots }()
	record, err := s.repo.UserByEmail(ctx, p.User.Email)
	if errors.Is(err, ErrNotFound) || (err == nil && !record.Active) {
		return unauthorized()
	}
	if err != nil {
		return internal(err)
	}
	candidate := current
	if len(current) > 128 || !utf8.ValidString(current) {
		candidate = "invalid oversized password"
	}
	match, err := VerifyPassword(record.PasswordHash, candidate)
	if err != nil {
		return internal(err)
	}
	if !match || len(current) > 128 {
		return apperror.New(apperror.Validation, "Current password is incorrect", nil)
	}
	hash, err := HashPassword(next)
	if err != nil {
		return internal(err)
	}
	err = s.repo.ChangePassword(ctx, record.ID, record.PasswordHash, hash, p.SessionHash)
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.Conflict, "Password was changed concurrently; try again", nil)
	}
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	hash, ok := tokenHash(token)
	if !ok {
		return Principal{}, unauthorized()
	}
	session, err := s.repo.SessionByHash(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		return Principal{}, unauthorized()
	}
	if err != nil {
		return Principal{}, internal(err)
	}
	if !session.Active || !session.ExpiresAt.After(s.now()) {
		return Principal{}, unauthorized()
	}
	return Principal{User: session.User, SessionHash: hash, CSRFToken: session.CSRFToken, ExpiresAt: session.ExpiresAt}, nil
}
func (s *Service) Logout(ctx context.Context, p Principal) error {
	if err := s.repo.DeleteSession(ctx, p.SessionHash); err != nil {
		return internal(err)
	}
	return nil
}
func (s *Service) CleanupSessions(ctx context.Context) (int64, error) {
	n, err := s.repo.CleanupSessions(ctx)
	if err != nil {
		return 0, internal(err)
	}
	return n, nil
}
func unauthorized() error {
	return apperror.New(apperror.Unauthorized, "Invalid credentials or session", nil)
}
func internal(err error) error { return apperror.New(apperror.Internal, "", err) }
func randomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func tokenHash(token string) ([32]byte, bool) {
	if len(token) != 43 {
		return [32]byte{}, false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(token)), true
}

// Bound concurrent Argon2 work to prevent request bursts exhausting memory.
func (s *Service) acquireHashSlot(ctx context.Context) error {
	select {
	case s.hashSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
