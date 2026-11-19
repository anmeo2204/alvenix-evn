package postgres

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang-core/backend/internal/modules/content"
)

func lockContent(ctx context.Context, tx pgx.Tx, id string) (content.Content, error) {
	return scanLifecycle(tx.QueryRow(ctx, `SELECT `+columns+` FROM contents WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id))
}

func validateMedia(ctx context.Context, tx pgx.Tx, refs []content.MediaReference, public bool) error {
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, strings.ToLower(r.MediaID))
	}
	sort.Strings(ids)
	var previous string
	for _, id := range ids {
		if id == previous {
			continue
		}
		previous = id
		var visibility, status string
		err := tx.QueryRow(ctx, `SELECT visibility,status FROM media WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, id).Scan(&visibility, &status)
		if err == pgx.ErrNoRows {
			if public {
				return content.ErrMediaUnavailable
			}
			return content.ErrMediaNotFound
		}
		if err != nil {
			return err
		}
		if public && (visibility != "public" || status != "ready") {
			return content.ErrMediaUnavailable
		}
	}
	return nil
}
func allMedia(ctx context.Context, tx pgx.Tx, id string) ([]content.MediaReference, error) {
	rows, err := tx.Query(ctx, `SELECT media_id::text,role,position FROM content_media WHERE content_id=$1 ORDER BY media_id,role`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []content.MediaReference{}
	for rows.Next() {
		var r content.MediaReference
		if err := rows.Scan(&r.MediaID, &r.Role, &r.Position); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}
func validateAllMedia(ctx context.Context, tx pgx.Tx, id string) error {
	refs, err := allMedia(ctx, tx, id)
	if err != nil {
		return err
	}
	return validateMedia(ctx, tx, refs, true)
}
func syncEmbedded(ctx context.Context, tx pgx.Tx, c content.Content) error {
	ids, err := content.EmbeddedMedia(c.Body)
	if err != nil {
		return err
	}
	refs := make([]content.MediaReference, 0, len(ids))
	for i, id := range ids {
		refs = append(refs, content.MediaReference{MediaID: id, Role: "embedded", Position: i})
	}
	if c.Status == content.StatusPublished {
		old, e := allMedia(ctx, tx, c.ID)
		if e != nil {
			return e
		}
		if e = validateMedia(ctx, tx, append(structured(old), refs...), true); e != nil {
			return e
		}
	}
	if err = validateMedia(ctx, tx, refs, c.Status == content.StatusPublished); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM content_media WHERE content_id=$1 AND role='embedded'`, c.ID); err != nil {
		return err
	}
	for _, r := range refs {
		if _, err = tx.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role,position) VALUES($1,$2,'embedded',$3)`, c.ID, r.MediaID, r.Position); err != nil {
			return err
		}
	}
	return nil
}
func structured(refs []content.MediaReference) []content.MediaReference {
	out := []content.MediaReference{}
	for _, r := range refs {
		if r.Role != "embedded" {
			out = append(out, r)
		}
	}
	// Stored rows may have position ties from historical data; sorting must still work.
	return sortStructured(out)
}
func (r *Repository) GetMedia(ctx context.Context, id string) ([]content.MediaReference, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = lockContent(ctx, tx, id); err != nil {
		return nil, err
	}
	refs, err := allMedia(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return structured(refs), tx.Commit(ctx)
}
func (r *Repository) ReplaceMedia(ctx context.Context, id string, refs []content.MediaReference) ([]content.MediaReference, error) {
	refs, err := content.NormalizeMedia(refs)
	if err != nil {
		return nil, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	c, err := lockContent(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if c.Status == content.StatusPublished {
		old, e := allMedia(ctx, tx, id)
		if e != nil {
			return nil, e
		}
		combined := append([]content.MediaReference{}, refs...)
		for _, ref := range old {
			if ref.Role == "embedded" {
				combined = append(combined, ref)
			}
		}
		if e = validateMedia(ctx, tx, combined, true); e != nil {
			return nil, e
		}
	}
	if err = validateMedia(ctx, tx, refs, c.Status == content.StatusPublished); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM content_media WHERE content_id=$1 AND role <> 'embedded'`, id); err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if _, err = tx.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role,position) VALUES($1,$2,$3,$4)`, id, ref.MediaID, ref.Role, ref.Position); err != nil {
			return nil, err
		}
	}
	if c.Status == content.StatusPublished {
		if err = validateAllMedia(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	return refs, tx.Commit(ctx)
}

func sortStructured(refs []content.MediaReference) []content.MediaReference {
	rank := map[string]int{"featured": 0, "gallery": 1, "attachment": 2}
	sort.Slice(refs, func(i, j int) bool {
		a, b := refs[i], refs[j]
		if a.Role != b.Role {
			return rank[a.Role] < rank[b.Role]
		}
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		return a.MediaID < b.MediaID
	})
	return refs
}
