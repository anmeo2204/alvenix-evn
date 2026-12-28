package identity

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("identity record not found")
var ErrEmailExists = errors.New("email already exists")

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	// AvatarVersion is 0 without an avatar; the client appends it to the avatar URL.
	AvatarVersion int64 `json:"avatar_version"`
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
	// ChangePassword replaces the hash only while it still equals old and the user is
	// active, bumps auth_generation (fences in-flight logins) and deletes every session
	// of the user except keep. ErrNotFound when the hash changed concurrently.
	// UpdateDisplayName sets the user's own display name; ErrNotFound for an unknown user.
	UpdateDisplayName(ctx context.Context, userID, name string) error
	SetAvatar(ctx context.Context, userID, mime string, data []byte) error
	// DeleteAvatar is idempotent. Avatar returns ErrNotFound when the user has none.
	DeleteAvatar(ctx context.Context, userID string) error
	Avatar(ctx context.Context, userID string) (Avatar, error)
	ChangePassword(ctx context.Context, userID, old, new string, keep [32]byte) error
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
