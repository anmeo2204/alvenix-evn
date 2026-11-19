package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"golang-core/backend/internal/modules/media"
)

const fence = ` id=$1 AND status='running' AND claim_token=$2 AND lease_until>clock_timestamp()`

func (r *Repository) ClaimImage(ctx context.Context) (media.ImageJob, error) {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return media.ImageJob{}, e
	}
	defer tx.Rollback(ctx)
	var j media.ImageJob
	e = tx.QueryRow(ctx, `SELECT j.id::text,j.attempts FROM media_jobs j JOIN media m ON m.id=j.media_id WHERE j.job_type='image-v1' AND m.kind='image' AND m.status='processing' AND m.deleted_at IS NULL AND ((j.status='queued' AND j.run_after<=clock_timestamp()) OR (j.status='running' AND j.lease_until<=clock_timestamp())) ORDER BY j.run_after,j.id FOR UPDATE OF j SKIP LOCKED LIMIT 1`).Scan(&j.ID, &j.Attempts)
	if errors.Is(e, pgx.ErrNoRows) {
		return j, media.ErrUnavailable
	}
	if e != nil {
		return j, e
	}
	exhausted := j.Attempts >= media.MaxClaims
	e = tx.QueryRow(ctx, `UPDATE media_jobs SET status='running',attempts=LEAST(attempts+1,5),claim_token=gen_random_uuid(),lease_until=clock_timestamp()+interval '150 seconds',updated_at=now() WHERE id=$1 RETURNING claim_token::text,attempts,media_id::text`, j.ID).Scan(&j.Token, &j.Attempts, &j.Media.ID)
	if e != nil {
		return j, e
	}
	e = tx.QueryRow(ctx, `SELECT storage_backend,original_key,kind,verified_mime,bytes,checksum FROM media WHERE id=$1`, j.Media.ID).Scan(&j.Media.Backend, &j.Media.Key, &j.Media.Kind, &j.Media.MIME, &j.Media.Bytes, &j.Media.Checksum)
	if e != nil {
		return j, e
	}
	if exhausted {
		var locked string
		if e = tx.QueryRow(ctx, `SELECT id::text FROM media WHERE id=$1 FOR UPDATE`, j.Media.ID).Scan(&locked); e != nil {
			return j, e
		}
		tag, failErr := tx.Exec(ctx, `UPDATE media_jobs SET status='failed',safe_error_code='attempts_exhausted',safe_error_message='Image processing failed',lease_until=NULL,claim_token=NULL WHERE`+fence, j.ID, j.Token)
		if failErr != nil {
			return j, failErr
		}
		if tag.RowsAffected() != 1 {
			return j, media.ErrUnavailable
		}
		if e == nil {
			_, e = tx.Exec(ctx, `UPDATE media SET status='failed',updated_at=now() WHERE id=$1`, j.Media.ID)
		}
		if e != nil {
			return j, e
		}
		if e = tx.Commit(ctx); e != nil {
			return j, e
		}
		return media.ImageJob{}, media.ErrUnavailable
	}
	return j, tx.Commit(ctx)
}
func lockJob(ctx context.Context, tx pgx.Tx, j media.ImageJob) error {
	var id string
	e := tx.QueryRow(ctx, `SELECT id::text FROM media_jobs WHERE`+fence+` FOR UPDATE`, j.ID, j.Token).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return media.ErrUnavailable
	}
	return e
}
func (r *Repository) ReserveImages(ctx context.Context, j media.ImageJob, v []media.Variant) error {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = lockJob(ctx, tx, j); e != nil {
		return e
	}
	if len(v) != 3 {
		return media.ErrUnavailable
	}
	for _, o := range v {
		_, e = tx.Exec(ctx, `INSERT INTO media_variant_objects(storage_key,job_id,claim_token,storage_backend,variant_key) VALUES($1,$2,$3,$4,$5)`, o.Key, j.ID, j.Token, j.Media.Backend, o.Name)
		if e != nil {
			return e
		}
	}
	if e = lockJob(ctx, tx, j); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (r *Repository) PublishImages(ctx context.Context, j media.ImageJob, v []media.Variant) error {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = lockJob(ctx, tx, j); e != nil {
		return e
	}
	if len(v) != 3 {
		return media.ErrUnavailable
	}
	for _, o := range v {
		tag, e := tx.Exec(ctx, `INSERT INTO media_variants(media_id,variant_key,storage_backend,storage_key,verified_mime,bytes,checksum) SELECT $1,variant_key,storage_backend,storage_key::text,$2,$3,$4 FROM media_variant_objects WHERE storage_key=$5 AND job_id=$6 AND claim_token=$7 AND variant_key=$8 AND NOT published`, j.Media.ID, o.MIME, o.Bytes, o.Checksum, o.Key, j.ID, j.Token, o.Name)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return media.ErrUnavailable
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE media_variant_objects SET published=true WHERE job_id=$1 AND claim_token=$2`, j.ID, j.Token); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE media SET status='ready',updated_at=now() WHERE id=$1 AND status='processing' AND deleted_at IS NULL`, j.Media.ID)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return media.ErrUnavailable
	}
	tag, e = tx.Exec(ctx, `UPDATE media_jobs SET status='succeeded',claim_token=NULL,lease_until=NULL,updated_at=now() WHERE`+fence, j.ID, j.Token)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return media.ErrUnavailable
	}

	return tx.Commit(ctx)
}
func (r *Repository) FailImage(ctx context.Context, j media.ImageJob, code string, terminal bool) error {
	if code != "invalid_image" {
		code = "processing_unavailable"
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = lockJob(ctx, tx, j); e != nil {
		return e
	}
	final := terminal || j.Attempts >= media.MaxClaims
	status := "queued"
	if final {
		status = "failed"
	}
	if final {
		if _, e = tx.Exec(ctx, `UPDATE media SET status='failed',updated_at=now() WHERE id=$1 AND status='processing'`, j.Media.ID); e != nil {
			return e
		}
	}
	tag, e := tx.Exec(ctx, `UPDATE media_jobs SET status=$3,run_after=clock_timestamp()+$4::double precision*interval '1 second',claim_token=NULL,lease_until=NULL,safe_error_code=$5,safe_error_message='Image processing failed',updated_at=now() WHERE`+fence, j.ID, j.Token, status, media.RetryDelay(j.Attempts).Seconds(), code)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return media.ErrUnavailable
	}

	return tx.Commit(ctx)
}
func (r *Repository) ReleaseImage(ctx context.Context, j media.ImageJob) error {
	tag, e := r.pool.Exec(ctx, `UPDATE media_jobs SET status='queued',run_after=clock_timestamp(),claim_token=NULL,lease_until=NULL,updated_at=now() WHERE`+fence, j.ID, j.Token)
	if e == nil && tag.RowsAffected() != 1 {
		return media.ErrUnavailable
	}
	return e
}
func (r *Repository) AbandonedImages(ctx context.Context, limit int) ([]media.VariantObject, error) {
	rows, e := r.pool.Query(ctx, `WITH doomed AS (SELECT o.storage_key FROM media_variant_objects o JOIN media_jobs j ON j.id=o.job_id WHERE NOT o.published AND o.cleanup_after<=clock_timestamp() AND NOT (j.status='running' AND j.claim_token=o.claim_token AND j.lease_until>clock_timestamp()) ORDER BY o.cleanup_after LIMIT $1 FOR UPDATE OF o SKIP LOCKED) UPDATE media_variant_objects o SET cleanup_after=clock_timestamp()+interval '1 hour' FROM doomed d WHERE o.storage_key=d.storage_key RETURNING o.storage_backend,o.storage_key::text`, min(max(limit, 1), 1000))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var result []media.VariantObject
	for rows.Next() {
		var o media.VariantObject
		if e = rows.Scan(&o.Backend, &o.Key); e != nil {
			return nil, e
		}
		result = append(result, o)
	}
	return result, rows.Err()
}

// ReadyVariants only returns published variants belonging to live ready Media.
func (r *Repository) ReadyVariants(ctx context.Context, id string) ([]media.Variant, error) {
	rows, e := r.pool.Query(ctx, `SELECT v.variant_key,v.storage_key,v.verified_mime,v.checksum,v.bytes FROM media_variants v JOIN media m ON m.id=v.media_id WHERE m.id=$1 AND m.status='ready' AND m.deleted_at IS NULL ORDER BY v.variant_key`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []media.Variant
	for rows.Next() {
		var v media.Variant
		if e = rows.Scan(&v.Name, &v.Key, &v.MIME, &v.Checksum, &v.Bytes); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
