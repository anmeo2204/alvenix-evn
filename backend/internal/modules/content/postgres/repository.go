package postgres

import (
	"context"
	"errors"
	"fmt"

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
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM contents WHERE id = $1`, id))
}

func (r *Repository) List(ctx context.Context, p content.ListParams) (content.ListResult, error) {
	order, ok := orderBy[[2]string{p.Sort, p.Order}]
	if !ok {
		return content.ListResult{}, fmt.Errorf("unsupported sort %q order %q", p.Sort, p.Order)
	}
	// Both variants are fixed strings; only values are bound as parameters.
	countSQL := `SELECT count(*) FROM contents`
	listSQL := `SELECT ` + columns + ` FROM contents ORDER BY ` + order + ` LIMIT $1 OFFSET $2`
	args := []any{p.PerPage, int64(p.Page-1) * int64(p.PerPage)}
	var countArgs []any
	if p.Status != "" {
		countSQL = `SELECT count(*) FROM contents WHERE status = $1`
		listSQL = `SELECT ` + columns + ` FROM contents WHERE status = $1 ORDER BY ` + order + ` LIMIT $2 OFFSET $3`
		countArgs = []any{string(p.Status)}
		args = append(countArgs, args...)
	}
	var result content.ListResult
	if err := r.pool.QueryRow(ctx, countSQL, countArgs...).Scan(&result.Total); err != nil {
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
