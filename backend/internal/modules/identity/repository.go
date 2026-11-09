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
	PasswordHash string `json:"-"`
	Active       bool   `json:"-"`
}

type Session struct {
	TokenHash [32]byte
	User      User
	Active    bool
	CreatedAt time.Time
	ExpiresAt time.Time
	CSRFToken string
}

type Repository interface {
	CreateUser(context.Context, UserRecord) error
	UserByEmail(context.Context, string) (UserRecord, error)
	// ReplaceSession inserts and revokes the previous token atomically.
	ReplaceSession(context.Context, Session, *[32]byte) error
	SessionByHash(context.Context, [32]byte) (Session, error)
	DeleteSession(context.Context, [32]byte) error
	CleanupSessions(context.Context) (int64, error)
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
