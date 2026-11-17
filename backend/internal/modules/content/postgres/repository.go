package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `id::text, title, slug, body, status, created_at, updated_at`

// orderBy is the only source of ORDER BY text. Keys come from validated
// params; client strings are never concatenated into SQL.
var orderBy = map[[2]string]string{
	{content.SortCreatedAt, content.OrderAsc}:  "created_at ASC, id ASC",
	{content.SortCreatedAt, content.OrderDesc}: "created_at DESC, id DESC",
	{content.SortUpdatedAt, content.OrderAsc}:  "updated_at ASC, id ASC",
	{content.SortUpdatedAt, content.OrderDesc}: "updated_at DESC, id DESC",
	{content.SortTitle, content.OrderAsc}:      "title ASC, id ASC",
	{content.SortTitle, content.OrderDesc}:     "title DESC, id DESC",
}

func (r *Repository) Create(ctx context.Context, c content.Content) (content.Content, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO contents (title, slug, body, status) VALUES ($1, $2, $3, $4) RETURNING `+columns,
		c.Title, c.Slug, c.Body, string(c.Status))
	return scan(row)
}

func (r *Repository) ByID(ctx context.Context, id string) (content.Content, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM contents WHERE id = $1 AND deleted_at IS NULL`, id))
}

// Update is one statement: COALESCE keeps every field the caller did not send,
// and updated_at is set explicitly (there is no trigger). A slug equal to the
// row's own slug is not a unique violation.
func (r *Repository) Update(ctx context.Context, id string, p content.UpdateParams) (content.Content, error) {
	return scan(r.pool.QueryRow(ctx,
		`UPDATE contents SET title = COALESCE($2, title), slug = COALESCE($3, slug), body = COALESCE($4, body), `+
			`status = COALESCE($5, status), updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING `+columns,
		id, p.Title, p.Slug, p.Body, p.Status))
}

// Delete only sets deleted_at; updated_at stays as it was.
func (r *Repository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE contents SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return content.ErrNotFound
	}
	return nil
}

func (r *Repository) List(ctx context.Context, p content.ListParams) (content.ListResult, error) {
	order, ok := orderBy[[2]string{p.Sort, p.Order}]
	if !ok {
		return content.ListResult{}, fmt.Errorf("unsupported sort %q order %q", p.Sort, p.Order)
	}
	// SQL text is only fixed fragments joined here; placeholder numbers come from
	// len(filterArgs) and every client value is bound as a parameter. The link
	// tables are only read, inside EXISTS, and are never joined: an entry linked
	// to a category or tag appears once.
	where := `deleted_at IS NULL`
	var filterArgs []any
	addFilter := func(fragment string, value any) {
		filterArgs = append(filterArgs, value)
		where += fragment + strconv.Itoa(len(filterArgs)) + `)`
	}
	if p.Status != "" {
		filterArgs = append(filterArgs, string(p.Status))
		where += ` AND status = $` + strconv.Itoa(len(filterArgs))
	}
	if p.CategoryID != "" {
		addFilter(` AND EXISTS (SELECT 1 FROM content_categories WHERE content_id = contents.id AND category_id = $`, p.CategoryID)
	}
	if p.TagID != "" {
		addFilter(` AND EXISTS (SELECT 1 FROM content_tags WHERE content_id = contents.id AND tag_id = $`, p.TagID)
	}
	n := len(filterArgs)
	countSQL := `SELECT count(*) FROM contents WHERE ` + where
	listSQL := `SELECT ` + columns + ` FROM contents WHERE ` + where + ` ORDER BY ` + order +
		` LIMIT $` + strconv.Itoa(n+1) + ` OFFSET $` + strconv.Itoa(n+2)
	args := append(slices.Clone(filterArgs), p.PerPage, int64(p.Page-1)*int64(p.PerPage))
	var result content.ListResult
	if err := r.pool.QueryRow(ctx, countSQL, filterArgs...).Scan(&result.Total); err != nil {
		return content.ListResult{}, err
	}
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return content.ListResult{}, err
	}
	defer rows.Close()
	result.Items = []content.Content{}
	for rows.Next() {
		c, err := scan(rows)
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

func scan(row pgx.Row) (content.Content, error) {
	var c content.Content
	var status string
	err := row.Scan(&c.ID, &c.Title, &c.Slug, &c.Body, &status, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return content.Content{}, mapError(err)
	}
	c.Status = content.Status(status)
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, nil
}

func mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return content.ErrNotFound
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "contents_slug_key" {
		return content.ErrSlugExists
	}
	return err
}
