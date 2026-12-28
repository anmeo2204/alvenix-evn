package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/identity"
)

type Repository struct{ pool *pgxpool.Pool }

// avatarVersion is a select-list expression over the users row aliased u: 0 without an avatar.
const avatarVersion = `COALESCE((SELECT (extract(epoch FROM a.updated_at)*1000000)::bigint FROM user_avatars a WHERE a.user_id=u.id),0)`

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) CreateUser(ctx context.Context, u identity.UserRecord) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO users (id,email,password_hash,active) VALUES ($1,$2,$3,$4)`, u.ID, u.Email, u.PasswordHash, u.Active)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "users_email_key" {
		return identity.ErrEmailExists
	}
	return err
}
func (r *Repository) UserByEmail(ctx context.Context, email string) (identity.UserRecord, error) {
	var u identity.UserRecord
	err := r.pool.QueryRow(ctx, `SELECT u.id::text,u.email,u.display_name,`+avatarVersion+`,u.password_hash,u.active,u.auth_generation FROM users u WHERE u.email=$1`, email).Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarVersion, &u.PasswordHash, &u.Active, &u.AuthGeneration)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, identity.ErrNotFound
	}
	return u, err
}
func (r *Repository) ReplaceSession(ctx context.Context, s *identity.Session, previous *[32]byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Lock the user until commit so an inactive user cannot create a new session.
	var active bool
	var generation int64
	var email string
	err = tx.QueryRow(ctx, `SELECT active,auth_generation,email FROM users WHERE id=$1 FOR SHARE`, s.User.ID).Scan(&active, &generation, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !active || generation != s.AuthGeneration {
		return identity.ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO sessions (token_hash,user_id,created_at,expires_at,csrf_token) VALUES ($1,$2,$3,$4,$5)`, s.TokenHash[:], s.User.ID, s.CreatedAt, s.ExpiresAt, s.CSRFToken)
	if err != nil {
		return err
	}
	if previous != nil {
		if _, err = tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, previous[:]); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.User.Email = email
	return nil
}
func (r *Repository) SessionByHash(ctx context.Context, hash [32]byte) (identity.Session, error) {
	s := identity.Session{TokenHash: hash}
	err := r.pool.QueryRow(ctx, `SELECT u.id::text,u.email,u.display_name,`+avatarVersion+`,u.active,s.created_at,s.expires_at,s.csrf_token FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, hash[:]).Scan(&s.User.ID, &s.User.Email, &s.User.DisplayName, &s.User.AvatarVersion, &s.Active, &s.CreatedAt, &s.ExpiresAt, &s.CSRFToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, identity.ErrNotFound
	}
	return s, err
}
func (r *Repository) DeleteSession(ctx context.Context, hash [32]byte) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, hash[:])
	return err
}
func (r *Repository) CleanupSessions(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at<=now()`)
	return tag.RowsAffected(), err
}
func (r *Repository) UpdateDisplayName(ctx context.Context, userID, name string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET display_name=$2, updated_at=clock_timestamp() WHERE id=$1::uuid`, userID, name)
	if err == nil && tag.RowsAffected() != 1 {
		return identity.ErrNotFound
	}
	return err
}
func (r *Repository) SetAvatar(ctx context.Context, userID, mime string, data []byte) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO user_avatars (user_id,mime,data) VALUES ($1::uuid,$2,$3) ON CONFLICT (user_id) DO UPDATE SET mime=EXCLUDED.mime,data=EXCLUDED.data,updated_at=clock_timestamp()`, userID, mime, data)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23503" {
		return identity.ErrNotFound
	}
	return err
}
func (r *Repository) DeleteAvatar(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM user_avatars WHERE user_id=$1::uuid`, userID)
	return err
}
func (r *Repository) Avatar(ctx context.Context, userID string) (identity.Avatar, error) {
	var a identity.Avatar
	err := r.pool.QueryRow(ctx, `SELECT mime,data,(extract(epoch FROM updated_at)*1000000)::bigint FROM user_avatars WHERE user_id=$1::uuid`, userID).Scan(&a.MIME, &a.Data, &a.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, identity.ErrNotFound
	}
	return a, err
}
func (r *Repository) ChangePassword(ctx context.Context, userID, old, new string, keep [32]byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$3, auth_generation=auth_generation+1, updated_at=clock_timestamp() WHERE id=$1::uuid AND password_hash=$2 AND active`, userID, old, new)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return identity.ErrNotFound
	}
	if _, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1::uuid AND token_hash<>$2`, userID, keep[:]); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (r *Repository) UpdatePasswordHash(ctx context.Context, userID, old, new string) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET password_hash=$3 WHERE id=$1 AND password_hash=$2`, userID, old, new)
	return err
}
