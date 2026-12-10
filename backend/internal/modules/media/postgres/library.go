package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/media"
)

const mediaColumns = `id::text,name,verified_mime,bytes,checksum,kind,visibility,status,created_at,storage_backend,original_key,folder_id::text`

type scanner interface{ Scan(...any) error }

func scanMedia(row scanner) (media.Media, error) {
	var m media.Media
	e := row.Scan(&m.ID, &m.Name, &m.MIME, &m.Bytes, &m.Checksum, &m.Kind, &m.Visibility, &m.Status, &m.CreatedAt, &m.Backend, &m.Key, &m.FolderID)
	return m, dbError(e)
}
func dbError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return media.NotFound()
	}
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.Code {
		case "23503", "23505", "23514":
			return media.Conflict()
		case "22P02":
			return media.Validation()
		}
	}
	return e
}
func (r *Repository) GetMedia(ctx context.Context, id string) (media.Media, error) {
	return scanMedia(r.pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id=$1 AND deleted_at IS NULL`, id))
}
func (r *Repository) ListMedia(ctx context.Context, f media.Filter) ([]media.Media, int, error) {
	where := ` FROM media WHERE deleted_at IS NULL AND ($1::uuid IS NULL OR folder_id=$1) AND ($2='' OR kind=$2) AND ($3='' OR status=$3)`
	var total int
	if e := r.pool.QueryRow(ctx, `SELECT count(*)`+where, f.FolderID, f.Kind, f.Status).Scan(&total); e != nil {
		return nil, 0, e
	}
	rows, e := r.pool.Query(ctx, `SELECT `+mediaColumns+where+` ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`, f.FolderID, f.Kind, f.Status, f.PerPage, (f.Page-1)*f.PerPage)
	if e != nil {
		return nil, 0, e
	}
	defer rows.Close()
	items := []media.Media{}
	for rows.Next() {
		m, e := scanMedia(rows)
		if e != nil {
			return nil, 0, e
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}
func (r *Repository) UpdateMedia(ctx context.Context, id string, p media.Patch) (media.Media, error) {
	return scanMedia(r.pool.QueryRow(ctx, `UPDATE media SET name=COALESCE($2,name),folder_id=CASE WHEN $3 THEN $4::uuid ELSE folder_id END,updated_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING `+mediaColumns, id, p.Name, p.FolderSet, p.FolderID))
}
func (r *Repository) SetVisibility(ctx context.Context, id string, public bool) (media.Media, error) {
	tx, e := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return media.Media{}, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	m, e := scanMedia(tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id))
	if e != nil {
		return m, e
	}
	if public && m.Status != "ready" {
		return m, media.Conflict()
	}
	if !public {
		var blocked bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM content_media cm JOIN contents c ON c.id=cm.content_id WHERE cm.media_id=$1 AND c.deleted_at IS NULL AND c.status='published')`, id).Scan(&blocked)
		if e != nil {
			return m, e
		}
		if blocked {
			return m, media.Conflict()
		}
	}
	visibility := "private"
	if public {
		visibility = "public"
	}
	m, e = scanMedia(tx.QueryRow(ctx, `UPDATE media SET visibility=$2,updated_at=now() WHERE id=$1 RETURNING `+mediaColumns, id, visibility))
	if e != nil {
		return m, e
	}
	return m, tx.Commit(ctx)
}

const folderColumns = `id::text,parent_id::text,name,created_at,updated_at`

func scanFolder(row scanner) (media.Folder, error) {
	var f media.Folder
	e := row.Scan(&f.ID, &f.ParentID, &f.Name, &f.CreatedAt, &f.UpdatedAt)
	return f, dbError(e)
}
func (r *Repository) ListFolders(ctx context.Context) ([]media.Folder, error) {
	rows, e := r.pool.Query(ctx, `SELECT `+folderColumns+` FROM media_folders ORDER BY name,id`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []media.Folder{}
	for rows.Next() {
		f, e := scanFolder(rows)
		if e != nil {
			return nil, e
		}
		items = append(items, f)
	}
	return items, rows.Err()
}
func (r *Repository) CreateFolder(ctx context.Context, p media.FolderPatch) (media.Folder, error) {
	return scanFolder(r.pool.QueryRow(ctx, `INSERT INTO media_folders(name,parent_id) VALUES($1,$2) RETURNING `+folderColumns, p.Name, p.ParentID))
}
func (r *Repository) UpdateFolder(ctx context.Context, id string, p media.FolderPatch) (media.Folder, error) {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return media.Folder{}, e
	}
	defer tx.Rollback(ctx)
	// Serialize hierarchy edits so two concurrent moves cannot create a cycle.
	if _, e = tx.Exec(ctx, `LOCK TABLE media_folders IN SHARE ROW EXCLUSIVE MODE`); e != nil {
		return media.Folder{}, e
	}
	if p.ParentSet && p.ParentID != nil {
		var cycle bool
		e = tx.QueryRow(ctx, `WITH RECURSIVE ancestors AS (SELECT id,parent_id FROM media_folders WHERE id=$1 UNION SELECT f.id,f.parent_id FROM media_folders f JOIN ancestors a ON f.id=a.parent_id) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=$2)`, p.ParentID, id).Scan(&cycle)
		if e != nil {
			return media.Folder{}, e
		}
		if cycle {
			return media.Folder{}, media.Conflict()
		}
	}
	f, e := scanFolder(tx.QueryRow(ctx, `UPDATE media_folders SET name=COALESCE($2,name),parent_id=CASE WHEN $3 THEN $4::uuid ELSE parent_id END,updated_at=now() WHERE id=$1 RETURNING `+folderColumns, id, p.Name, p.ParentSet, p.ParentID))
	if e != nil {
		return f, e
	}
	return f, tx.Commit(ctx)
}
func (r *Repository) DeleteFolder(ctx context.Context, id string) error {
	tag, e := r.pool.Exec(ctx, `DELETE FROM media_folders WHERE id=$1`, id)
	if e != nil {
		return dbError(e)
	}
	if tag.RowsAffected() == 0 {
		return media.NotFound()
	}
	return nil
}
func (r *Repository) Delivery(ctx context.Context, id, variant string, public bool) (media.Media, error) {
	if variant == "" {
		return scanMedia(r.pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id=$1 AND deleted_at IS NULL AND status='ready' AND (NOT $2 OR visibility='public')`, id, public))
	}
	return scanMedia(r.pool.QueryRow(ctx, `SELECT m.id::text,m.name,v.verified_mime,v.bytes,v.checksum,m.kind,m.visibility,m.status,m.created_at,v.storage_backend,v.storage_key,m.folder_id::text FROM media m JOIN media_variants v ON v.media_id=m.id WHERE m.id=$1 AND v.variant_key=$2 AND m.deleted_at IS NULL AND m.status='ready' AND (NOT $3 OR m.visibility='public')`, id, variant, public))
}

// DeleteMedia never locks Content: the blocker uses a fresh READ COMMITTED
// snapshot after the exclusive Media lock has waited for Content writers.
func (r *Repository) DeleteMedia(ctx context.Context, id string) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = scanMedia(tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id)); err != nil {
		return err
	}
	var blocked bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM content_media cm JOIN contents c ON c.id=cm.content_id WHERE cm.media_id=$1 AND c.deleted_at IS NULL)`, id).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return media.Conflict()
	}
	if _, err = tx.Exec(ctx, `WITH ts AS MATERIALIZED (SELECT clock_timestamp() AS at) UPDATE media SET deleted_at=ts.at,retention_until=ts.at+interval '30 days',updated_at=ts.at FROM ts WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const deletedFilter = ` FROM media WHERE deleted_at IS NOT NULL AND purged_at IS NULL`

func (r *Repository) ListDeleted(ctx context.Context, page, perPage int) ([]media.DeletedMedia, int, error) {
	var total int
	if e := r.pool.QueryRow(ctx, `SELECT count(*)`+deletedFilter).Scan(&total); e != nil {
		return nil, 0, e
	}
	rows, e := r.pool.Query(ctx, `SELECT `+mediaColumns+`,deleted_at,retention_until`+deletedFilter+` ORDER BY deleted_at DESC,id LIMIT $1 OFFSET $2`, perPage, (page-1)*perPage)
	if e != nil {
		return nil, 0, e
	}
	defer rows.Close()
	items := []media.DeletedMedia{}
	for rows.Next() {
		var m media.DeletedMedia
		if e = rows.Scan(&m.ID, &m.Name, &m.MIME, &m.Bytes, &m.Checksum, &m.Kind, &m.Visibility, &m.Status, &m.CreatedAt, &m.Backend, &m.Key, &m.FolderID, &m.DeletedAt, &m.RetentionUntil); e != nil {
			return nil, 0, e
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

// ListVariants returns safe metadata only; storage backend, key and checksum stay out.
func (r *Repository) ListVariants(ctx context.Context, id string) ([]media.VariantInfo, error) {
	var live bool
	if e := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media WHERE id=$1 AND deleted_at IS NULL)`, id).Scan(&live); e != nil {
		return nil, dbError(e)
	}
	if !live {
		return nil, media.NotFound()
	}
	rows, e := r.pool.Query(ctx, `SELECT v.variant_key,v.verified_mime,v.bytes FROM media_variants v JOIN media m ON m.id=v.media_id WHERE m.id=$1 AND m.deleted_at IS NULL AND m.status='ready' ORDER BY v.variant_key`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []media.VariantInfo{}
	for rows.Next() {
		var v media.VariantInfo
		if e = rows.Scan(&v.Variant, &v.MIME, &v.Bytes); e != nil {
			return nil, e
		}
		items = append(items, v)
	}
	return items, rows.Err()
}
