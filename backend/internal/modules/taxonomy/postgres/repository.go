// Package postgres implements taxonomy.Repository on PostgreSQL. All locking
// is done by the database (row locks and one advisory lock); there is no Go
// mutex or in-process state. Every method runs in READ COMMITTED unless noted,
// so each statement sees what the previous lock holder committed.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/taxonomy"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ taxonomy.Repository = (*Repository)(nil)

// reparentLockKey is the advisory lock key of this module. Every change of a
// category's parent to another category takes it first, so two reparents never
// check for a cycle against each other's uncommitted state.
const reparentLockKey int64 = 0x7461786f6e6f6d79 // "taxonomy"

const (
	categoryColumns = `c.id::text, c.name, c.slug, c.parent_id::text, c.sort_order, c.created_at, c.updated_at`
	tagColumns      = `t.id::text, t.name, t.slug, t.created_at, t.updated_at`
	categoryOrder   = `ORDER BY c.name COLLATE "C" ASC, c.id ASC`
	treeOrder       = `ORDER BY c.sort_order ASC, c.name COLLATE "C" ASC, c.id ASC`
	tagOrder        = `ORDER BY t.name COLLATE "C" ASC, t.id ASC`

	categorySlugKey      = "categories_slug_key"
	tagSlugKey           = "tags_slug_key"
	categoryParentFKey   = "categories_parent_id_fkey"
	pgUniqueViolation    = "23505"
	pgForeignKeyViolated = "23503"
)

// ---- categories ----

// insertCategorySQL puts the new row at the end of its level: one after the
// largest sort_order of its siblings (0 for the first child). The caller holds
// the module advisory lock, so two inserts never read the same maximum.
const insertCategorySQL = `INSERT INTO categories AS c (name, slug, parent_id, sort_order) VALUES ($1, $2, $3::uuid, ` +
	`COALESCE((SELECT max(s.sort_order) + 1 FROM categories s WHERE s.parent_id IS NOT DISTINCT FROM $3::uuid), 0)) RETURNING ` + categoryColumns

func (r *Repository) CreateCategory(ctx context.Context, c taxonomy.Category) (taxonomy.Category, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return taxonomy.Category{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, reparentLockKey); err != nil {
		return taxonomy.Category{}, err
	}
	if c.ParentID != nil {
		// The key-share lock keeps the parent from being deleted until this
		// transaction ends. A parent that is already gone is reported here; the
		// foreign key is the backstop for the same case.
		var one int
		err = tx.QueryRow(ctx, `SELECT 1 FROM categories WHERE id = $1::uuid FOR KEY SHARE`, *c.ParentID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return taxonomy.Category{}, taxonomy.ErrParentNotFound
		}
		if err != nil {
			return taxonomy.Category{}, err
		}
	}
	created, err := scanCategory(tx.QueryRow(ctx, insertCategorySQL, c.Name, c.Slug, c.ParentID))
	if err != nil {
		return taxonomy.Category{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return taxonomy.Category{}, fmt.Errorf("commit transaction: %w", err)
	}
	return created, nil
}

func (r *Repository) CategoryByID(ctx context.Context, id string) (taxonomy.Category, error) {
	return scanCategory(r.pool.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories c WHERE c.id = $1::uuid`, id))
}

func (r *Repository) ListCategories(ctx context.Context, limit, offset int) ([]taxonomy.Category, int, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM categories`).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := queryCategories(ctx, tx, `SELECT `+categoryColumns+` FROM categories c `+categoryOrder+` LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) AllCategories(ctx context.Context) ([]taxonomy.Category, error) {
	return queryCategories(ctx, r.pool, `SELECT `+categoryColumns+` FROM categories c `+treeOrder)
}

// updateCategorySQL is one statement. COALESCE keeps a field the caller did
// not send; $4 says whether parent_id ($5, possibly NULL) is sent.
const updateCategorySQL = `UPDATE categories AS c SET name = COALESCE($2, c.name), slug = COALESCE($3, c.slug), ` +
	`parent_id = CASE WHEN $4::boolean THEN $5::uuid ELSE c.parent_id END, ` +
	`sort_order = CASE WHEN $4::boolean AND c.parent_id IS DISTINCT FROM $5::uuid THEN ` +
	`COALESCE((SELECT max(s.sort_order) + 1 FROM categories s WHERE s.parent_id IS NOT DISTINCT FROM $5::uuid), 0) ELSE c.sort_order END, ` +
	`updated_at = now() ` +
	`WHERE c.id = $1::uuid RETURNING ` + categoryColumns

// descendantsSQL answers whether $2 is $1 itself or one of its descendants.
// UNION (not UNION ALL) keeps the walk finite even on corrupt data.
const descendantsSQL = `WITH RECURSIVE descendants(id) AS (
	SELECT id FROM categories WHERE parent_id = $1::uuid
	UNION
	SELECT c.id FROM categories c JOIN descendants d ON c.parent_id = d.id
) SELECT $1::uuid = $2::uuid OR EXISTS (SELECT 1 FROM descendants WHERE id = $2::uuid)`

func (r *Repository) UpdateCategory(ctx context.Context, id string, u taxonomy.CategoryUpdate) (taxonomy.Category, error) {
	if !u.Parent.Set {
		return scanCategory(r.pool.QueryRow(ctx, updateCategorySQL, id, u.Name, u.Slug, false, nil))
	}
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return taxonomy.Category{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	// First statement: serialize every reparent. The later statements run after
	// the previous holder committed and see its change.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, reparentLockKey); err != nil {
		return taxonomy.Category{}, err
	}
	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM categories WHERE id = $1::uuid FOR NO KEY UPDATE`, id).Scan(&one); err != nil {
		return taxonomy.Category{}, mapCategoryError(err)
	}
	if u.Parent.ID != nil {
		err = tx.QueryRow(ctx, `SELECT 1 FROM categories WHERE id = $1::uuid FOR KEY SHARE`, *u.Parent.ID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return taxonomy.Category{}, taxonomy.ErrParentNotFound
		}
		if err != nil {
			return taxonomy.Category{}, err
		}
		var cycle bool
		if err := tx.QueryRow(ctx, descendantsSQL, id, *u.Parent.ID).Scan(&cycle); err != nil {
			return taxonomy.Category{}, err
		}
		if cycle {
			return taxonomy.Category{}, taxonomy.ErrCycle
		}
	}
	updated, err := scanCategory(tx.QueryRow(ctx, updateCategorySQL, id, u.Name, u.Slug, true, u.Parent.ID))
	if err != nil {
		return taxonomy.Category{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return taxonomy.Category{}, fmt.Errorf("commit transaction: %w", err)
	}
	return updated, nil
}

// MoveCategory swaps the category with its neighbour in the same level. The
// level is renumbered 0..n-1 first, so legacy rows that all hold 0 (ordered by
// name) get distinct values. Only sort_order changes; updated_at stays.
func (r *Repository) MoveCategory(ctx context.Context, id string, dir taxonomy.MoveDirection) (taxonomy.Category, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return taxonomy.Category{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, reparentLockKey); err != nil {
		return taxonomy.Category{}, err
	}
	var parent *string
	if err := tx.QueryRow(ctx, `SELECT parent_id::text FROM categories WHERE id = $1::uuid`, id).Scan(&parent); err != nil {
		return taxonomy.Category{}, mapCategoryError(err)
	}
	rows, err := tx.Query(ctx, `SELECT c.id::text FROM categories c WHERE c.parent_id IS NOT DISTINCT FROM $1::uuid `+treeOrder, parent)
	if err != nil {
		return taxonomy.Category{}, err
	}
	ids := []string{}
	at := -1
	for rows.Next() {
		var sibling string
		if err := rows.Scan(&sibling); err != nil {
			rows.Close()
			return taxonomy.Category{}, err
		}
		if sibling == id {
			at = len(ids)
		}
		ids = append(ids, sibling)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return taxonomy.Category{}, err
	}
	other := at - 1
	if dir == taxonomy.MoveDown {
		other = at + 1
	}
	if other >= 0 && other < len(ids) {
		ids[at], ids[other] = ids[other], ids[at]
	}
	if _, err := tx.Exec(ctx, `UPDATE categories c SET sort_order = v.pos::int - 1 `+
		`FROM unnest($1::text[]::uuid[]) WITH ORDINALITY AS v(id, pos) WHERE c.id = v.id AND c.sort_order <> v.pos::int - 1`, ids); err != nil {
		return taxonomy.Category{}, err
	}
	moved, err := scanCategory(tx.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories c WHERE c.id = $1::uuid`, id))
	if err != nil {
		return taxonomy.Category{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return taxonomy.Category{}, fmt.Errorf("commit transaction: %w", err)
	}
	return moved, nil
}

// DeleteCategory relies on the parent foreign key (no ON DELETE action) to
// refuse a category that has children, including a child created concurrently.
func (r *Repository) DeleteCategory(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM categories WHERE id = $1::uuid`, id)
	if err != nil {
		if constraintOf(err, pgForeignKeyViolated) == categoryParentFKey {
			return taxonomy.ErrCategoryHasChildren
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return taxonomy.ErrCategoryNotFound
	}
	return nil
}

// ---- tags ----

func (r *Repository) CreateTag(ctx context.Context, t taxonomy.Tag) (taxonomy.Tag, error) {
	return scanTag(r.pool.QueryRow(ctx,
		`INSERT INTO tags AS t (name, slug) VALUES ($1, $2) RETURNING `+tagColumns, t.Name, t.Slug))
}

func (r *Repository) TagByID(ctx context.Context, id string) (taxonomy.Tag, error) {
	return scanTag(r.pool.QueryRow(ctx, `SELECT `+tagColumns+` FROM tags t WHERE t.id = $1::uuid`, id))
}

func (r *Repository) ListTags(ctx context.Context, limit, offset int) ([]taxonomy.Tag, int, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tags`).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := queryTags(ctx, tx, `SELECT `+tagColumns+` FROM tags t `+tagOrder+` LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) UpdateTag(ctx context.Context, id string, u taxonomy.TagUpdate) (taxonomy.Tag, error) {
	return scanTag(r.pool.QueryRow(ctx,
		`UPDATE tags AS t SET name = COALESCE($2, t.name), slug = COALESCE($3, t.slug), updated_at = now() `+
			`WHERE t.id = $1::uuid RETURNING `+tagColumns, id, u.Name, u.Slug))
}

func (r *Repository) DeleteTag(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM tags WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return taxonomy.ErrTagNotFound
	}
	return nil
}

// ---- links between content and taxonomy ----

// linkSpec holds the fixed SQL of one link table. The statements for the two
// tables have the same shape; only table and column names differ.
type linkSpec struct {
	lockRefs    string // $1 = ids, ordered lock of the referenced rows
	deleteStale string // $1 = content id, $2 = ids to keep
	insert      string // $1 = content id, $2 = ids
	refNotFound error
}

var categoryLinks = linkSpec{
	lockRefs:    `SELECT id FROM categories WHERE id = ANY($1::text[]::uuid[]) ORDER BY id FOR KEY SHARE`,
	deleteStale: `DELETE FROM content_categories WHERE content_id = $1::uuid AND NOT (category_id = ANY($2::text[]::uuid[]))`,
	insert: `INSERT INTO content_categories (content_id, category_id) ` +
		`SELECT $1::uuid, u.id FROM unnest($2::text[]::uuid[]) AS u(id) ON CONFLICT DO NOTHING`,
	refNotFound: taxonomy.ErrCategoryRefNotFound,
}

var tagLinks = linkSpec{
	lockRefs:    `SELECT id FROM tags WHERE id = ANY($1::text[]::uuid[]) ORDER BY id FOR KEY SHARE`,
	deleteStale: `DELETE FROM content_tags WHERE content_id = $1::uuid AND NOT (tag_id = ANY($2::text[]::uuid[]))`,
	insert: `INSERT INTO content_tags (content_id, tag_id) ` +
		`SELECT $1::uuid, u.id FROM unnest($2::text[]::uuid[]) AS u(id) ON CONFLICT DO NOTHING`,
	refNotFound: taxonomy.ErrTagRefNotFound,
}

const (
	categoriesOfContentSQL = `SELECT ` + categoryColumns + ` FROM content_categories cc JOIN categories c ON c.id = cc.category_id ` +
		`WHERE cc.content_id = $1::uuid ` + categoryOrder
	tagsOfContentSQL = `SELECT ` + tagColumns + ` FROM content_tags ct JOIN tags t ON t.id = ct.tag_id ` +
		`WHERE ct.content_id = $1::uuid ` + tagOrder
)

func (r *Repository) CategoriesOfContent(ctx context.Context, contentID string) ([]taxonomy.Category, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := requireLiveContent(ctx, tx, contentID, ""); err != nil {
		return nil, err
	}
	return queryCategories(ctx, tx, categoriesOfContentSQL, contentID)
}

func (r *Repository) TagsOfContent(ctx context.Context, contentID string) ([]taxonomy.Tag, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := requireLiveContent(ctx, tx, contentID, ""); err != nil {
		return nil, err
	}
	return queryTags(ctx, tx, tagsOfContentSQL, contentID)
}

func (r *Repository) ReplaceContentCategories(ctx context.Context, contentID string, ids []string) ([]taxonomy.Category, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := replaceLinks(ctx, tx, categoryLinks, contentID, ids); err != nil {
		return nil, err
	}
	items, err := queryCategories(ctx, tx, categoriesOfContentSQL, contentID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return items, nil
}

func (r *Repository) ReplaceContentTags(ctx context.Context, contentID string, ids []string) ([]taxonomy.Tag, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := replaceLinks(ctx, tx, tagLinks, contentID, ids); err != nil {
		return nil, err
	}
	items, err := queryTags(ctx, tx, tagsOfContentSQL, contentID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return items, nil
}

// requireLiveContent reads contents and never writes it. lock is "" for a
// plain read or a locking clause for the replace transaction.
func requireLiveContent(ctx context.Context, tx pgx.Tx, contentID, lock string) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM contents WHERE id = $1::uuid AND deleted_at IS NULL`+lock, contentID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return taxonomy.ErrContentNotFound
	}
	return err
}

// replaceLinks runs steps 1 to 4 of a replace. The content row is locked FOR NO
// KEY UPDATE first and before any id is checked: soft delete is a non-key
// UPDATE, which FOR KEY SHARE would not block. The referenced rows are locked
// FOR KEY SHARE in id order, so a concurrent delete of one of them either
// finishes first (reported as a missing reference) or waits and then cascades
// over the committed links.
func replaceLinks(ctx context.Context, tx pgx.Tx, spec linkSpec, contentID string, ids []string) error {
	if err := requireLiveContent(ctx, tx, contentID, ` FOR NO KEY UPDATE`); err != nil {
		return err
	}
	if ids == nil {
		// A nil slice is sent as NULL, which would make NOT (x = ANY(NULL)) match nothing.
		ids = []string{}
	}
	rows, err := tx.Query(ctx, spec.lockRefs, ids)
	if err != nil {
		return err
	}
	found := 0
	for rows.Next() {
		found++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(ids) {
		return spec.refNotFound
	}
	if _, err := tx.Exec(ctx, spec.deleteStale, contentID, ids); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, spec.insert, contentID, ids)
	return err
}

// ---- helpers ----

func (r *Repository) begin(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	tx, err := r.pool.BeginTx(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	return tx, nil
}

func scanCategory(row pgx.Row) (taxonomy.Category, error) {
	var c taxonomy.Category
	if err := row.Scan(&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return taxonomy.Category{}, mapCategoryError(err)
	}
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, nil
}

func scanTag(row pgx.Row) (taxonomy.Tag, error) {
	var t taxonomy.Tag
	if err := row.Scan(&t.ID, &t.Name, &t.Slug, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return taxonomy.Tag{}, mapTagError(err)
	}
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func queryCategories(ctx context.Context, q querier, sql string, args ...any) ([]taxonomy.Category, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []taxonomy.Category{}
	for rows.Next() {
		var c taxonomy.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
		items = append(items, c)
	}
	return items, rows.Err()
}

func queryTags(ctx context.Context, q querier, sql string, args ...any) ([]taxonomy.Tag, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []taxonomy.Tag{}
	for rows.Next() {
		var t taxonomy.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
		items = append(items, t)
	}
	return items, rows.Err()
}

// constraintOf returns the constraint name of a PostgreSQL error with the given
// SQLSTATE, or "" for any other error.
func constraintOf(err error, code string) string {
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == code {
		return pgerr.ConstraintName
	}
	return ""
}

// mapCategoryError maps by constraint name. Any other error, including other
// PostgreSQL errors, passes through unmapped.
func mapCategoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return taxonomy.ErrCategoryNotFound
	}
	if constraintOf(err, pgUniqueViolation) == categorySlugKey {
		return taxonomy.ErrCategorySlugTaken
	}
	if constraintOf(err, pgForeignKeyViolated) == categoryParentFKey {
		return taxonomy.ErrParentNotFound
	}
	return err
}

func mapTagError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return taxonomy.ErrTagNotFound
	}
	if constraintOf(err, pgUniqueViolation) == tagSlugKey {
		return taxonomy.ErrTagSlugTaken
	}
	return err
}
