package postgres

import (
	"context"

	"golang-core/backend/internal/modules/media"
)

func (r *Repository) AuditObjects(ctx context.Context, limit, offset int) ([]media.AuditObject, error) {
	// A bounded ordered page lets operators cover the full keyspace by moving
	// audit-offset. Metadata remains the sole source of object ownership.
	rows, e := r.pool.Query(ctx, `SELECT backend,key,bytes,checksum,present FROM (
		SELECT m.storage_backend backend,m.original_key key,m.bytes,m.checksum,(m.purged_at IS NULL) present,m.id::text media_id,'0' sort_key
		FROM media m
		UNION ALL
		SELECT v.storage_backend,v.storage_key,v.bytes,v.checksum,(m.purged_at IS NULL),m.id::text,'1'||v.variant_key
		FROM media_variants v JOIN media m ON m.id=v.media_id
	) objects ORDER BY media_id,sort_key LIMIT $1 OFFSET $2`, limit, offset)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []media.AuditObject
	for rows.Next() {
		var o media.AuditObject
		if e = rows.Scan(&o.Media.Backend, &o.Media.Key, &o.Media.Bytes, &o.Media.Checksum, &o.Present); e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
