package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/media"
)

type lifecycleClaim struct {
	tx      pgx.Tx
	id      string
	now     bool // operator purge: retention is ignored
	objects []media.Media
}

func (c *lifecycleClaim) Objects() []media.Media { return c.objects }
func (c *lifecycleClaim) Close(ctx context.Context) error {
	e := c.tx.Rollback(ctx)
	if errors.Is(e, pgx.ErrTxClosed) {
		return nil
	}
	return e
}
func (c *lifecycleClaim) Restore(ctx context.Context) (media.Media, error) {
	m, e := scanMedia(c.tx.QueryRow(ctx, `UPDATE media SET deleted_at=NULL,retention_until=NULL,visibility='private',updated_at=clock_timestamp() WHERE id=$1 AND deleted_at IS NOT NULL AND purged_at IS NULL AND retention_until>clock_timestamp() RETURNING `+mediaColumns, c.id))
	if e != nil {
		return m, e
	}
	return m, c.tx.Commit(ctx)
}
func (c *lifecycleClaim) Purge(ctx context.Context) error {
	tag, e := c.tx.Exec(ctx, `UPDATE media SET purged_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1 AND deleted_at IS NOT NULL AND purged_at IS NULL AND ($2 OR retention_until<=clock_timestamp())`, c.id, c.now)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		if c.now {
			return media.Conflict()
		}
		return media.ErrUnavailable
	}
	return c.tx.Commit(ctx)
}

// DueMedia only suggests candidates. ClaimLifecycle rechecks every condition
// after taking the exclusive Media lock and never takes a job or Content lock.
func (r *Repository) DueMedia(ctx context.Context, limit int) ([]string, error) {
	rows, e := r.pool.Query(ctx, `SELECT m.id::text FROM media m WHERE m.deleted_at IS NOT NULL AND m.purged_at IS NULL AND m.retention_until<=clock_timestamp()
		AND NOT EXISTS(SELECT 1 FROM content_media cm JOIN contents c ON c.id=cm.content_id WHERE cm.media_id=m.id AND c.deleted_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM media_jobs j WHERE j.media_id=m.id AND j.status='running' AND j.lease_until>clock_timestamp())
		ORDER BY m.retention_until,m.id LIMIT $1`, limit)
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
func (r *Repository) ClaimLifecycle(ctx context.Context, id string, purge bool) (media.LifecycleClaim, error) {
	return r.claim(ctx, id, purge, false)
}

// ClaimPurgeNow skips the retention check and reports NotFound/Conflict, not ErrUnavailable.
func (r *Repository) ClaimPurgeNow(ctx context.Context, id string) (media.LifecycleClaim, error) {
	return r.claim(ctx, id, true, true)
}
func (r *Repository) claim(ctx context.Context, id string, purge, now bool) (media.LifecycleClaim, error) {
	unavailable := media.ErrUnavailable
	if now {
		unavailable = media.Conflict()
	}
	tx, e := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return nil, e
	}
	defer func() {
		if e != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	var original media.Media
	// Database time determines eligibility; the lock serializes restore and purge.
	lock := ` FOR UPDATE`
	if now {
		lock += ` NOWAIT`
	} else if purge {
		lock += ` SKIP LOCKED`
	}
	e = tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id=$1`+lock, id).Scan(&original.ID, &original.Name, &original.MIME, &original.Bytes, &original.Checksum, &original.Kind, &original.Visibility, &original.Status, &original.CreatedAt, &original.Backend, &original.Key, &original.FolderID)
	if errors.Is(e, pgx.ErrNoRows) {
		if purge && !now {
			e = media.ErrUnavailable
		} else {
			e = media.NotFound()
		}
		return nil, e
	}
	var pgErr *pgconn.PgError
	if now && errors.As(e, &pgErr) && pgErr.Code == "55P03" {
		e = media.Conflict()
		return nil, e
	}
	if e != nil {
		return nil, e
	}
	var eligible bool
	if now {
		e = tx.QueryRow(ctx, `SELECT deleted_at IS NOT NULL AND purged_at IS NULL FROM media WHERE id=$1`, id).Scan(&eligible)
	} else if purge {
		e = tx.QueryRow(ctx, `SELECT deleted_at IS NOT NULL AND purged_at IS NULL AND retention_until<=clock_timestamp() FROM media WHERE id=$1`, id).Scan(&eligible)
	} else {
		e = tx.QueryRow(ctx, `SELECT deleted_at IS NOT NULL AND purged_at IS NULL AND retention_until>clock_timestamp() FROM media WHERE id=$1`, id).Scan(&eligible)
	}
	if e != nil {
		return nil, e
	}
	if !eligible {
		e = media.Conflict()
		if now {
			e = media.NotFound()
		} else if purge {
			e = media.ErrUnavailable
		}
		return nil, e
	}
	if purge {
		var blocked bool
		// Fresh READ COMMITTED snapshots observe completed Content link writes
		// and valid leases without reversing the established row-lock order.
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM content_media cm JOIN contents c ON c.id=cm.content_id WHERE cm.media_id=$1 AND c.deleted_at IS NULL)`, id).Scan(&blocked)
		if e != nil {
			return nil, e
		}
		if blocked {
			e = unavailable
			return nil, e
		}
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_jobs WHERE media_id=$1 AND status='running' AND lease_until>clock_timestamp())`, id).Scan(&blocked)
		if e != nil {
			return nil, e
		}
		if blocked {
			e = unavailable
			return nil, e
		}
	}
	c := &lifecycleClaim{tx: tx, id: id, now: now, objects: []media.Media{original}}
	if original.Kind == "image" && original.Status == "ready" || purge {
		rows, queryErr := tx.Query(ctx, `SELECT storage_backend,storage_key,bytes,checksum FROM media_variants WHERE media_id=$1 ORDER BY variant_key`, id)
		if queryErr != nil {
			e = queryErr
			return nil, e
		}
		for rows.Next() {
			var o media.Media
			if e = rows.Scan(&o.Backend, &o.Key, &o.Bytes, &o.Checksum); e != nil {
				break
			}
			c.objects = append(c.objects, o)
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			return nil, e
		}
	}
	return c, nil
}
