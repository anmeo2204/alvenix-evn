package postgres

import (
	"context"

	"golang-core/backend/internal/modules/content"
)

// Public queries. Visibility is status = 'published' on a live row; scheduled_at
// never decides it. The SQL is fixed text and every value is a bound parameter.
const (
	publicCountSQL = `SELECT count(*) FROM contents WHERE status = 'published' AND deleted_at IS NULL`
	publicListSQL  = `SELECT ` + columns + ` FROM contents WHERE status = 'published' AND deleted_at IS NULL ` +
		`ORDER BY published_at DESC, id DESC LIMIT $1 OFFSET $2`
	publicBySlugSQL = `SELECT ` + columns + ` FROM contents WHERE slug = $1 AND status = 'published' AND deleted_at IS NULL`
)

// ListPublished returns one page of published live rows, newest published_at
// first with id DESC as tie-breaker, plus the total of such rows.
func (r *Repository) ListPublished(ctx context.Context, page, perPage int) (content.ListResult, error) {
	var result content.ListResult
	if err := r.pool.QueryRow(ctx, publicCountSQL).Scan(&result.Total); err != nil {
		return content.ListResult{}, err
	}
	rows, err := r.pool.Query(ctx, publicListSQL, perPage, int64(page-1)*int64(perPage))
	if err != nil {
		return content.ListResult{}, err
	}
	defer rows.Close()
	result.Items = []content.Content{}
	for rows.Next() {
		c, err := scanLifecycle(rows)
		if err != nil {
			return content.ListResult{}, err
		}
		result.Items = append(result.Items, c)
	}
	if err := rows.Err(); err != nil {
		return content.ListResult{}, err
	}
	return result, nil
}

// PublishedBySlug returns content.ErrNotFound unless a published live row has
// exactly this slug.
func (r *Repository) PublishedBySlug(ctx context.Context, slug string) (content.Content, error) {
	return scanLifecycle(r.pool.QueryRow(ctx, publicBySlugSQL, slug))
}
