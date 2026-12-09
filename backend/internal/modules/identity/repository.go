package identity

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("identity record not found")
var ErrEmailExists = errors.New("email already exists")

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type UserRecord struct {
	User
	AuthGeneration int64  `json:"-"`
	PasswordHash   string `json:"-"`
	Active         bool   `json:"-"`
}

type Session struct {
	AuthGeneration int64 `json:"-"`
	TokenHash      [32]byte
	User           User
	Active         bool
	CreatedAt      time.Time
	ExpiresAt      time.Time
	CSRFToken      string
}

type Repository interface {
	CreateUser(context.Context, UserRecord) error
	UserByEmail(context.Context, string) (UserRecord, error)
	// ReplaceSession fences the captured generation and inserts/revokes tokens
	// atomically, returning the fresh locked email in the supplied session.
	ReplaceSession(context.Context, *Session, *[32]byte) error
	SessionByHash(context.Context, [32]byte) (Session, error)
	DeleteSession(context.Context, [32]byte) error
	CleanupSessions(context.Context) (int64, error)
	// UpdatePasswordHash replaces the hash only while it still equals old, so a
	// concurrent password change wins. It does not touch auth_generation or any
	// session, and matching no row is not an error.
	UpdatePasswordHash(ctx context.Context, userID, old, new string) error
}

type Principal struct {
	User        User
	SessionHash [32]byte
	CSRFToken   string
	ExpiresAt   time.Time
}
type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
