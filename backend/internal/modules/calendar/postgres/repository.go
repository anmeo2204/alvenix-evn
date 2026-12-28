package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/calendar"
	"time"
)

type Repository struct{ pool *pgxpool.Pool }

func New(p *pgxpool.Pool) *Repository { return &Repository{p} }
func mapErr(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) {
		if p.Code == "23505" && p.ConstraintName == "calendar_holidays_day_key" {
			return calendar.ErrHolidayExists
		}
		if p.Code == "23514" || p.Code == "23503" {
			return e
		}
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return calendar.ErrNotFound
	}
	return e
}
func scanHoliday(row pgx.Row) (calendar.Holiday, error) {
	var h calendar.Holiday
	e := row.Scan(&h.ID, &h.Day, &h.Label, &h.LunarLabel, &h.Kind)
	return h, mapErr(e)
}

const holidayCols = `id::text,day,label,lunar_label,kind`

func (r *Repository) CreateHoliday(c context.Context, h calendar.Holiday) (calendar.Holiday, error) {
	return scanHoliday(r.pool.QueryRow(c, `INSERT INTO calendar_holidays(day,label,lunar_label,kind) VALUES($1,$2,$3,$4) RETURNING `+holidayCols, h.Day, h.Label, h.LunarLabel, h.Kind))
}
func (r *Repository) UpdateHoliday(c context.Context, h calendar.Holiday) (calendar.Holiday, error) {
	return scanHoliday(r.pool.QueryRow(c, `UPDATE calendar_holidays SET day=$2,label=$3,lunar_label=$4,kind=$5,updated_at=now() WHERE id=$1 RETURNING `+holidayCols, h.ID, h.Day, h.Label, h.LunarLabel, h.Kind))
}
func (r *Repository) DeleteHoliday(c context.Context, id string) error {
	tag, e := r.pool.Exec(c, `DELETE FROM calendar_holidays WHERE id=$1`, id)
	if e != nil {
		return mapErr(e)
	}
	if tag.RowsAffected() == 0 {
		return calendar.ErrNotFound
	}
	return nil
}
func (r *Repository) ListHolidays(c context.Context, a, b time.Time) ([]calendar.Holiday, error) {
	rows, e := r.pool.Query(c, `SELECT `+holidayCols+` FROM calendar_holidays WHERE day BETWEEN $1 AND $2 ORDER BY day`, a, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []calendar.Holiday{}
	for rows.Next() {
		h, e := scanHoliday(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
func scanMonth(row pgx.Row) (calendar.Month, error) {
	var m calendar.Month
	e := row.Scan(&m.Year, &m.Month, &m.NormDays, &m.Status, &m.PublishedBy, &m.PublishedAt)
	return m, mapErr(e)
}

const monthCols = `year,month,norm_days,status,published_by::text,published_at`

func (r *Repository) GetMonth(c context.Context, y, m int) (calendar.Month, error) {
	return scanMonth(r.pool.QueryRow(c, `SELECT `+monthCols+` FROM calendar_months WHERE year=$1 AND month=$2`, y, m))
}
func (r *Repository) CreateMonth(c context.Context, m calendar.Month) (calendar.Month, error) {
	return scanMonth(r.pool.QueryRow(c, `INSERT INTO calendar_months(year,month,norm_days,status) VALUES($1,$2,$3,$4) ON CONFLICT(year,month) DO NOTHING RETURNING `+monthCols, m.Year, m.Month, m.NormDays, m.Status))
}
func (r *Repository) SetMonth(c context.Context, m calendar.Month) error {
	tag, e := r.pool.Exec(c, `UPDATE calendar_months SET norm_days=$3,updated_at=now() WHERE year=$1 AND month=$2 AND status='draft'`, m.Year, m.Month, m.NormDays)
	if e != nil {
		return mapErr(e)
	}
	if tag.RowsAffected() == 0 {
		return calendar.ErrNotFound
	}
	return nil
}
func (r *Repository) Transition(c context.Context, y, m int, x calendar.Month) error {
	tag, e := r.pool.Exec(c, `UPDATE calendar_months SET status=$3,published_by=$4,published_at=$5,updated_at=now() WHERE year=$1 AND month=$2 AND status=$6`, y, m, x.Status, x.PublishedBy, x.PublishedAt, map[calendar.MonthStatus]calendar.MonthStatus{calendar.Published: calendar.Draft, calendar.Locked: calendar.Published, calendar.Draft: calendar.Published}[x.Status])
	if e != nil {
		return mapErr(e)
	}
	if tag.RowsAffected() == 0 {
		return calendar.ErrInvalidTransition
	}
	return nil
}
func (r *Repository) DayKind(c context.Context, d time.Time) (string, error) {
	var k string
	e := r.pool.QueryRow(c, `SELECT kind FROM calendar_holidays WHERE day=$1`, d).Scan(&k)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	return k, e
}
func (r *Repository) Holidays(c context.Context, y, m int) ([]calendar.Holiday, error) {
	a := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	return r.ListHolidays(c, a, a.AddDate(0, 1, -1))
}
