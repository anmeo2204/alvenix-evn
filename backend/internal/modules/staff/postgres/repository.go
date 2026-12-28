package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/staff"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `id::text, hr_code, full_name, short_name, active, user_id::text, created_at, updated_at`

func scan(row pgx.Row) (staff.Employee, error) {
	var e staff.Employee
	var uid *string
	err := row.Scan(&e.ID, &e.HRCode, &e.FullName, &e.ShortName, &e.Active, &uid, &e.CreatedAt, &e.UpdatedAt)
	if uid != nil && *uid != "" {
		e.UserID = uid
	}
	return e, mapError(err)
}
func (r *Repository) Create(ctx context.Context, e staff.Employee) (staff.Employee, error) {
	return scan(r.pool.QueryRow(ctx, `INSERT INTO staff_employees(hr_code,full_name,short_name,user_id) VALUES($1,$2,$3,$4) RETURNING `+columns, e.HRCode, e.FullName, e.ShortName, e.UserID))
}
func (r *Repository) ByID(ctx context.Context, id string) (staff.Employee, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM staff_employees WHERE id=$1`, id))
}
func (r *Repository) Update(ctx context.Context, id string, p staff.UpdateInput) (staff.Employee, error) {
	var hr, full, short, uid any
	if p.HRCode != nil {
		hr = *p.HRCode
	}
	if p.FullName != nil {
		full = *p.FullName
	}
	if p.ShortName != nil {
		short = *p.ShortName
	}
	if p.UserID != nil {
		uid = *p.UserID
	}
	return scan(r.pool.QueryRow(ctx, `UPDATE staff_employees SET hr_code=COALESCE($2,hr_code),full_name=COALESCE($3,full_name),short_name=COALESCE($4,short_name),user_id=CASE WHEN $5::boolean THEN $6::uuid ELSE user_id END,updated_at=now() WHERE id=$1 RETURNING `+columns, id, hr, full, short, p.UserID != nil, uid))
}
func (r *Repository) List(ctx context.Context, p staff.ListParams) (staff.ListResult, error) {
	where := []string{`($1='' OR hr_code ILIKE '%'||$1||'%' OR full_name ILIKE '%'||$1||'%' OR short_name ILIKE '%'||$1||'%')`, `($2::boolean IS NULL OR active=$2)`}
	var active any
	if p.Active != nil {
		active = *p.Active
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM staff_employees WHERE `+strings.Join(where, " AND "), p.Q, active).Scan(&total); err != nil {
		return staff.ListResult{}, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM staff_employees WHERE `+strings.Join(where, " AND ")+` ORDER BY full_name,id LIMIT $3 OFFSET $4`, p.Q, active, p.PerPage, (p.Page-1)*p.PerPage)
	if err != nil {
		return staff.ListResult{}, err
	}
	defer rows.Close()
	out := staff.ListResult{Items: []staff.Employee{}, Total: total}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return staff.ListResult{}, err
		}
		out.Items = append(out.Items, e)
	}
	return out, rows.Err()
}
func (r *Repository) Deactivate(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE staff_employees SET active=false,updated_at=now() WHERE id=$1`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return staff.ErrNotFound
	}
	return nil
}
func (r *Repository) ListActive(ctx context.Context) ([]staff.Employee, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM staff_employees WHERE active ORDER BY full_name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []staff.Employee{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (r *Repository) ByShortNames(ctx context.Context, names []string) ([]staff.Employee, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM staff_employees WHERE lower(short_name)=ANY(SELECT lower(n) FROM unnest($1::text[]) AS n) ORDER BY short_name,id`, names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []staff.Employee{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "staff_employees_hr_code_key":
			return staff.ErrHRCodeExists
		case "staff_employees_short_name_lower_key":
			return staff.ErrShortNameExists
		}
	}
	return fmt.Errorf("staff postgres: %w", err)
}
