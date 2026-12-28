package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang-core/backend/internal/modules/media"
)

type Repository struct{ pool *pgxpool.Pool }

func New(p *pgxpool.Pool) *Repository { return &Repository{p} }
func (r *Repository) Create(ctx context.Context, i media.Intent) error {
	_, e := r.pool.Exec(ctx, `INSERT INTO media_upload_intents(media_id,storage_backend,original_key,name,deadline) VALUES($1,$2,$3,$4,$5)`, i.ID, i.Backend, i.Key, i.Name, i.Deadline)
	return e
}
func (r *Repository) Expired(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, e := r.pool.Query(ctx, `SELECT media_id::text FROM media_upload_intents WHERE state <> 'complete' AND deadline <= $1 ORDER BY deadline,media_id LIMIT $2`, now, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type claim struct {
	tx pgx.Tx
	i  media.Intent
}

func (r *Repository) Claim(ctx context.Context, id string) (media.Claim, error) {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	c := &claim{tx: tx}
	e = tx.QueryRow(ctx, `SELECT media_id::text,storage_backend,original_key,name,state,deadline FROM media_upload_intents WHERE media_id=$1 FOR UPDATE SKIP LOCKED`, id).Scan(&c.i.ID, &c.i.Backend, &c.i.Key, &c.i.Name, &c.i.State, &c.i.Deadline)
	if e != nil {
		_ = tx.Rollback(ctx)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, media.ErrUnavailable
		}
		return nil, e
	}
	return c, nil
}
func (c *claim) Intent() media.Intent { return c.i }
func (c *claim) Ready(ctx context.Context) (bool, error) {
	var ready bool
	e := c.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media WHERE id=$1 AND storage_backend=$2 AND original_key=$3)`, c.i.ID, c.i.Backend, c.i.Key).Scan(&ready)
	return ready, e
}
func (c *claim) Complete(ctx context.Context, m media.Media) error {
	m.Status = "ready"
	if m.Kind == "image" {
		m.Status = "processing"
	}
	_, e := c.tx.Exec(ctx, `INSERT INTO media(id,storage_backend,original_key,name,verified_mime,bytes,checksum,kind,visibility,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'private',$10,$9,$9)`, m.ID, m.Backend, m.Key, m.Name, m.MIME, m.Bytes, m.Checksum, m.Kind, m.CreatedAt, m.Status)
	if e != nil {
		return e
	}
	if m.Kind == "image" {
		if _, e = c.tx.Exec(ctx, `INSERT INTO media_jobs(media_id,job_type) VALUES($1,'image-v1')`, m.ID); e != nil {
			return e
		}
	}
	if _, e = c.tx.Exec(ctx, `UPDATE media_upload_intents SET state='complete',updated_at=now() WHERE media_id=$1`, c.i.ID); e != nil {
		return e
	}
	return c.tx.Commit(ctx)
}
func (c *claim) Retry(ctx context.Context, next time.Time) error {
	ready, e := c.Ready(ctx)
	if e != nil {
		return e
	}
	state := "cleanup"
	if ready {
		state = "complete"
	}
	_, e = c.tx.Exec(ctx, `UPDATE media_upload_intents SET state=$2,deadline=$3,cleanup_attempts=cleanup_attempts+1,updated_at=now() WHERE media_id=$1`, c.i.ID, state, next)
	if e != nil {
		return e
	}
	return c.tx.Commit(ctx)
}
func (c *claim) Close(ctx context.Context) error {
	e := c.tx.Rollback(ctx)
	if errors.Is(e, pgx.ErrTxClosed) {
		return nil
	}
	return e
}
