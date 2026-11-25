package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/managementpg"
)

const administrationColumns = `u.id::text,u.email,u.active,u.created_at,u.updated_at,EXISTS(SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=u.id AND lower(r.name)='developer')`

func scanAdministration(row pgx.Row) (identity.AdministrationUser, error) {
	var u identity.AdministrationUser
	err := row.Scan(&u.ID, &u.Email, &u.Active, &u.CreatedAt, &u.UpdatedAt, &u.ManagementProtected)
	if errors.Is(err, pgx.ErrNoRows) {
		err = identity.ErrNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, err
}
func (r *Repository) AdministrationUser(ctx context.Context, id string) (identity.AdministrationUser, error) {
	return scanAdministration(r.pool.QueryRow(ctx, `SELECT `+administrationColumns+` FROM users u WHERE u.id=$1::uuid`, id))
}
func (r *Repository) ListUsers(ctx context.Context, q identity.UserQuery) (identity.UserPage, error) {
	out := identity.UserPage{Items: []identity.AdministrationUser{}, Pagination: identity.UserPagination{Page: q.Page, PerPage: q.PerPage}}
	// One snapshot for totals and items, including empty/overflow pages. strpos
	// gives literal substring semantics for %, _ and backslash without LIKE.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	const filter = ` FROM users u WHERE ($1::text='' OR strpos(lower(u.email),lower($1))>0 OR u.id::text=lower($1)) AND ($2::boolean IS NULL OR u.active=$2)`
	err = tx.QueryRow(ctx, `SELECT count(*)`+filter, q.Q, q.Active).Scan(&out.Pagination.Total)
	if err != nil {
		return out, err
	}
	if out.Pagination.Total > 0 {
		out.Pagination.TotalPages = 1 + (out.Pagination.Total-1)/q.PerPage
	}
	if q.Page > out.Pagination.TotalPages {
		return out, tx.Commit(ctx)
	}
	rows, err := tx.Query(ctx, `SELECT `+administrationColumns+filter+` ORDER BY u.created_at DESC,u.id DESC LIMIT $3 OFFSET $4`, q.Q, q.Active, q.PerPage, (q.Page-1)*q.PerPage)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		u, e := scanAdministration(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		out.Items = append(out.Items, u)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

type administrationTx struct{ tx pgx.Tx }

func (r *Repository) InAdministrationTx(ctx context.Context, target string, permissions []string, fn func(identity.AdministrationTx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err = managementpg.Lock(ctx, tx, target, permissions...); err != nil {
		return err
	}
	if err = fn(&administrationTx{tx}); err != nil {
		return emailConflict(err)
	}
	return emailConflict(tx.Commit(ctx))
}
func emailConflict(err error) error {
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "users_email_key" {
		return identity.ErrEmailExists
	}
	return err
}
func (t *administrationTx) User(ctx context.Context, id string) (identity.AdministrationUser, error) {
	return scanAdministration(t.tx.QueryRow(ctx, `SELECT `+administrationColumns+` FROM users u WHERE u.id=$1::uuid`, id))
}
func (t *administrationTx) Insert(ctx context.Context, email, hash string) (identity.AdministrationUser, error) {
	var id string
	err := t.tx.QueryRow(ctx, `INSERT INTO users(id,email,password_hash,active) VALUES(gen_random_uuid(),$1,$2,true) RETURNING id::text`, email, hash).Scan(&id)
	if err != nil {
		return identity.AdministrationUser{}, emailConflict(err)
	}
	return t.User(ctx, id)
}
func (t *administrationTx) Update(ctx context.Context, id string, in identity.UserMutation) (identity.AdministrationUser, error) {
	old, err := t.User(ctx, id)
	if err != nil {
		return old, err
	}
	revoke := in.Revoke || in.PasswordHash != nil || (in.Email != nil && *in.Email != old.Email) || (in.Active != nil && old.Active && !*in.Active)
	publicChange := in.PasswordHash != nil || (in.Email != nil && *in.Email != old.Email) || (in.Active != nil && *in.Active != old.Active)
	_, err = t.tx.Exec(ctx, `UPDATE users SET email=COALESCE($2,email),active=COALESCE($3,active),password_hash=COALESCE($4,password_hash),auth_generation=auth_generation+CASE WHEN $5 THEN 1 ELSE 0 END,updated_at=CASE WHEN $6 THEN clock_timestamp() ELSE updated_at END WHERE id=$1::uuid`, id, in.Email, in.Active, in.PasswordHash, revoke, publicChange)
	if err != nil {
		return old, emailConflict(err)
	}
	if revoke {
		if _, err = t.tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1::uuid`, id); err != nil {
			return old, err
		}
	}
	if in.Active != nil {
		if err = managementpg.RequireAdmin(ctx, t.tx); err != nil {
			return old, err
		}
	}
	return t.User(ctx, id)
}
