package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `id::text, title, slug, body, status, created_at, updated_at, scheduled_at, published_at`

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
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return content.Content{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	// A row created as published gets its publish time here; the lifecycle
	// CHECK requires published_at exactly when the status is published.
	row := tx.QueryRow(ctx,
		`INSERT INTO contents (title, slug, body, status, published_at) VALUES ($1, $2, $3, $4::text, `+
			`CASE WHEN $4::text = 'published' THEN now() ELSE NULL END) RETURNING `+columns,
		c.Title, c.Slug, c.Body, string(c.Status))
	created, err := scanLifecycle(row)
	if err != nil {
		return content.Content{}, err
	}
	if err = syncEmbedded(ctx, tx, created); err != nil {
		return content.Content{}, err
	}
	if created.Status == content.StatusPublished {
		if err = validateAllMedia(ctx, tx, created.ID); err != nil {
			return content.Content{}, err
		}
	}
	return created, tx.Commit(ctx)
}

func (r *Repository) ByID(ctx context.Context, id string) (content.Content, error) {
	return scanLifecycle(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM contents WHERE id = $1 AND deleted_at IS NULL`, id))
}

// Update locks the live row and writes fields and embedded references in one
// transaction. Published entries validate every resulting reference before commit.
func (r *Repository) Update(ctx context.Context, id string, p content.UpdateParams) (content.Content, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return content.Content{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = lockContent(ctx, tx, id); err != nil {
		return content.Content{}, err
	}
	updated, err := scanLifecycle(tx.QueryRow(ctx,
		`UPDATE contents SET title = COALESCE($2, title), slug = COALESCE($3, slug), body = COALESCE($4, body), `+
			`status = COALESCE($5::text, status), `+
			`published_at = CASE WHEN COALESCE($5::text, status) = 'published' THEN COALESCE(published_at, now()) ELSE NULL END, `+
			`scheduled_at = CASE WHEN COALESCE($5::text, status) = 'scheduled' THEN scheduled_at ELSE NULL END, `+
			`publish_attempts = CASE WHEN COALESCE($5::text, status) = 'scheduled' THEN publish_attempts ELSE 0 END, `+
			`publish_retry_at = CASE WHEN COALESCE($5::text, status) = 'scheduled' THEN publish_retry_at ELSE NULL END, `+
			`publish_error = CASE WHEN COALESCE($5::text, status) = 'scheduled' THEN publish_error ELSE NULL END, `+
			`updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING `+columns,
		id, p.Title, p.Slug, p.Body, p.Status))
	if err != nil {
		return content.Content{}, err
	}
	if p.Body != nil {
		if err = syncEmbedded(ctx, tx, updated); err != nil {
			return content.Content{}, err
		}
	}
	if updated.Status == content.StatusPublished {
		if err = validateAllMedia(ctx, tx, id); err != nil {
			return content.Content{}, err
		}
	}
	return updated, tx.Commit(ctx)
}

// setClauses holds the SET list of each transition; updated_at is appended by
// transition. Only these fixed fragments become SQL text; ids, sources and the
// schedule time are bound parameters.
var setClauses = map[content.Transition]string{
	content.TransitionPublish:        `status = 'published', published_at = now(), scheduled_at = NULL`,
	content.TransitionSchedule:       `status = 'scheduled', scheduled_at = $3::timestamptz, published_at = NULL`,
	content.TransitionCancelSchedule: `status = 'draft', scheduled_at = NULL`,
	content.TransitionUnpublish:      `status = 'draft', published_at = NULL`,
	content.TransitionArchive:        `status = 'archived', scheduled_at = NULL, published_at = NULL`,
	content.TransitionRestore:        `status = 'draft'`,
}

func (r *Repository) Publish(ctx context.Context, id string) (content.Content, error) {
	return r.transition(ctx, content.TransitionPublish, id)
}

func (r *Repository) Schedule(ctx context.Context, id string, at time.Time) (content.Content, error) {
	return r.transition(ctx, content.TransitionSchedule, id, at)
}

func (r *Repository) CancelSchedule(ctx context.Context, id string) (content.Content, error) {
	return r.transition(ctx, content.TransitionCancelSchedule, id)
}

func (r *Repository) Unpublish(ctx context.Context, id string) (content.Content, error) {
	return r.transition(ctx, content.TransitionUnpublish, id)
}

func (r *Repository) Archive(ctx context.Context, id string) (content.Content, error) {
	return r.transition(ctx, content.TransitionArchive, id)
}

func (r *Repository) Restore(ctx context.Context, id string) (content.Content, error) {
	return r.transition(ctx, content.TransitionRestore, id)
}

// transition serializes on the live Content row. Publish and schedule validate
// the complete reference set before changing lifecycle fields in the transaction.
func (r *Repository) transition(ctx context.Context, t content.Transition, id string, extra ...any) (content.Content, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return content.Content{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	current, err := lockContent(ctx, tx, id)
	if err != nil {
		return content.Content{}, err
	}
	if !slices.Contains(t.Sources(), current.Status) {
		return content.Content{}, content.ErrInvalidState
	}
	if t == content.TransitionPublish || t == content.TransitionSchedule {
		if err = validateAllMedia(ctx, tx, id); err != nil {
			return content.Content{}, err
		}
	}
	names := []string{}
	for _, s := range t.Sources() {
		names = append(names, string(s))
	}
	args := append([]any{id, names}, extra...)
	changed, err := scanLifecycle(tx.QueryRow(ctx, `UPDATE contents SET `+setClauses[t]+`, publish_attempts=0, publish_retry_at=NULL, publish_error=NULL, updated_at=now() WHERE id=$1 AND status=ANY($2::text[]) RETURNING `+columns, args...))
	if err != nil {
		return content.Content{}, err
	}
	return changed, tx.Commit(ctx)
}

// duePickSQL claims the oldest due live scheduled rows. SKIP LOCKED makes
// concurrent workers (and rows locked by a transition) pass over each other
// instead of waiting, so each row is published by exactly one batch.
const duePickSQL = `SELECT id::text FROM contents WHERE status = 'scheduled' AND scheduled_at <= now() ` +
	`AND (publish_retry_at IS NULL OR publish_retry_at <= now()) AND deleted_at IS NULL ORDER BY scheduled_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`

// dueUpdateSQL publishes the claimed rows. The status and deleted_at guards
// repeat the pick conditions; the lifecycle CHECK holds because published_at is
// set and scheduled_at cleared together with the status.
const dueUpdateSQL = `UPDATE contents SET status = 'published', published_at = now(), scheduled_at = NULL, ` +
	`publish_attempts=0, publish_retry_at=NULL, publish_error=NULL, updated_at = now() WHERE id = ANY($1::uuid[]) AND status = 'scheduled' AND deleted_at IS NULL`

// PublishDue publishes at most limit due scheduled rows in one transaction and
// returns how many it changed. SQL/cancellation errors roll back the batch.
// Ineligible Media records a per-row retry while healthy rows publish. Errors keep their cause
// chain but are not mapped; their text never carries SQL or row values.
func (r *Repository) PublishDue(ctx context.Context, limit int) (int, error) {
	_, published, err := r.PublishDueBatch(ctx, limit)
	return published, err
}

// PublishDueBatch exposes claimed progress only to the internal worker.
func (r *Repository) PublishDueBatch(ctx context.Context, limit int) (claimed, published int, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, 0, dueFailure("begin publish due batch", err)
	}
	defer func() {
		// A cancelled ctx must not stop the rollback; bound it instead.
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx) // ErrTxClosed after Commit is expected
	}()
	rows, err := tx.Query(ctx, duePickSQL, limit)
	if err != nil {
		return 0, 0, dueFailure("select due content", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, dueFailure("scan due content", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, dueFailure("read due content", err)
	}
	if len(ids) == 0 {
		return 0, 0, nil
	}
	// Lock the union for the entire claim in UUID order before validating rows.
	// This also locks deleted Media; their references still cause a row retry.
	mediaRows, err := tx.Query(ctx, `SELECT m.id::text FROM media m WHERE EXISTS (
 SELECT 1 FROM content_media cm WHERE cm.media_id=m.id AND cm.content_id=ANY($1::uuid[])) ORDER BY m.id FOR SHARE`, ids)
	if err != nil {
		return 0, 0, dueFailure("lock due media", err)
	}
	for mediaRows.Next() {
		var id string
		if err := mediaRows.Scan(&id); err != nil {
			mediaRows.Close()
			return 0, 0, dueFailure("scan due media", err)
		}
	}
	mediaRows.Close()
	if err := mediaRows.Err(); err != nil {
		return 0, 0, dueFailure("read due media", err)
	}
	eligible := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := validateAllMedia(ctx, tx, id); err != nil {
			if !errors.Is(err, content.ErrMediaUnavailable) {
				return 0, 0, dueFailure("validate due media", err)
			}
			_, err = tx.Exec(ctx, `UPDATE contents SET publish_attempts=LEAST(publish_attempts+1,31),
    publish_retry_at=now()+make_interval(secs => LEAST(3600,30 * power(2,LEAST(publish_attempts,7)))::double precision),
    publish_error='media_unavailable' WHERE id=$1`, id)
			if err != nil {
				return 0, 0, dueFailure("retry due content", err)
			}
			continue
		}
		eligible = append(eligible, id)
	}
	tag, err := tx.Exec(ctx, dueUpdateSQL, eligible)
	if err != nil {
		return 0, 0, dueFailure("publish due content", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, dueFailure("commit publish due batch", err)
	}
	return len(ids), int(tag.RowsAffected()), nil
}

// dueError wraps a PublishDue error. Error() is the fixed operation text, so
// the driver message never leaks through it; Unwrap keeps the cause for
// errors.Is/As, and ConstraintName exposes the one extra field the worker may log.
type dueError struct {
	op         string
	cause      error
	constraint string
}

func dueFailure(op string, err error) error {
	e := &dueError{op: op, cause: err}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) {
		e.constraint = pgerr.ConstraintName
	}
	return e
}

func (e *dueError) Error() string          { return e.op + " failed" }
func (e *dueError) Unwrap() error          { return e.cause }
func (e *dueError) ConstraintName() string { return e.constraint }

// Delete only sets deleted_at; updated_at stays as it was.
func (r *Repository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE contents SET deleted_at = now(), publish_attempts=0, publish_retry_at=NULL, publish_error=NULL WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return content.ErrNotFound
	}
	return nil
}

// Undelete only clears deleted_at, so status, scheduled_at and published_at are
// kept; an overdue scheduled row is published by the next worker pass.
func (r *Repository) Undelete(ctx context.Context, id string) (content.Content, error) {
	return scanLifecycle(r.pool.QueryRow(ctx, `UPDATE contents SET deleted_at = NULL, updated_at = now() WHERE id = $1 AND deleted_at IS NOT NULL RETURNING `+columns, id))
}

// Purge deletes only soft-deleted rows. The RESTRICT foreign key of
// content_media (SQLSTATE 23001, or 23503) turns into ErrReferenced.
func (r *Repository) Purge(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM contents WHERE id = $1 AND deleted_at IS NOT NULL`, id)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && (pgerr.Code == "23001" || pgerr.Code == "23503") {
		return content.ErrReferenced
	}
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return content.ErrNotFound
	}
	return nil
}

// withDeleted lets scanLifecycle read one more trailing deleted_at column.
type withDeleted struct {
	pgx.Row
	at *time.Time
}

func (w withDeleted) Scan(dest ...any) error { return w.Row.Scan(append(dest, w.at)...) }

func (r *Repository) ListDeleted(ctx context.Context, page, perPage int) (content.DeletedListResult, error) {
	var result content.DeletedListResult
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE deleted_at IS NOT NULL`).Scan(&result.Total); err != nil {
		return content.DeletedListResult{}, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+columns+`, deleted_at FROM contents WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC, id DESC LIMIT $1 OFFSET $2`, perPage, int64(page-1)*int64(perPage))
	if err != nil {
		return content.DeletedListResult{}, err
	}
	defer rows.Close()
	result.Items = []content.DeletedContent{}
	for rows.Next() {
		var item content.DeletedContent
		if item.Content, err = scanLifecycle(withDeleted{rows, &item.DeletedAt}); err != nil {
			return content.DeletedListResult{}, err
		}
		item.DeletedAt = item.DeletedAt.UTC()
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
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

// scan reads the seven base columns (id through updated_at). Lifecycle fields
// stay nil. Every repository query selects `columns` and uses scanLifecycle.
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

// scanLifecycle reads `columns`: the base columns plus scheduled_at and
// published_at, converted to UTC when not NULL.
func scanLifecycle(row pgx.Row) (content.Content, error) {
	var c content.Content
	var status string
	err := row.Scan(&c.ID, &c.Title, &c.Slug, &c.Body, &status, &c.CreatedAt, &c.UpdatedAt, &c.ScheduledAt, &c.PublishedAt)
	if err != nil {
		return content.Content{}, mapError(err)
	}
	c.Status = content.Status(status)
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	for _, at := range []**time.Time{&c.ScheduledAt, &c.PublishedAt} {
		if *at != nil {
			utc := (**at).UTC()
			*at = &utc
		}
	}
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
