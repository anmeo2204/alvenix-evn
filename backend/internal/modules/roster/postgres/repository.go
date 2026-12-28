package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/roster"
	"time"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) ListAssignments(ctx context.Context, from, to time.Time) ([]roster.Assignment, error) {
	rows, e := r.pool.Query(ctx, `SELECT id::text,employee_id::text,shift_code,work_date FROM roster_assignments WHERE work_date >= $1 AND work_date <= $2 ORDER BY work_date,employee_id`, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []roster.Assignment{}
	for rows.Next() {
		var a roster.Assignment
		if e = rows.Scan(&a.ID, &a.EmployeeID, &a.ShiftCode, &a.Date); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (r *Repository) AssignmentByID(ctx context.Context, id string) (roster.Assignment, error) {
	var a roster.Assignment
	e := r.pool.QueryRow(ctx, `SELECT id::text,employee_id::text,shift_code,work_date FROM roster_assignments WHERE id=$1`, id).Scan(&a.ID, &a.EmployeeID, &a.ShiftCode, &a.Date)
	return a, mapError(e)
}
func (r *Repository) SwapByID(ctx context.Context, id string) (roster.Swap, error) {
	var s roster.Swap
	e := r.pool.QueryRow(ctx, `SELECT id::text,assignment_id::text,to_employee_id::text,reason,status,requested_by::text,decided_by::text,decided_at,created_at,from_employee_id::text,work_date,shift_code FROM roster_swaps WHERE id=$1`, id).Scan(&s.ID, &s.AssignmentID, &s.ToEmployeeID, &s.Reason, &s.Status, &s.RequestedBy, &s.DecidedBy, &s.DecidedAt, &s.CreatedAt, &s.FromEmployeeID, &s.WorkDate, &s.ShiftCode)
	return s, mapError(e)
}
func (r *Repository) CreateSwap(ctx context.Context, s roster.Swap) (roster.Swap, error) {
	e := r.pool.QueryRow(ctx, `INSERT INTO roster_swaps(assignment_id,to_employee_id,reason,status,requested_by,from_employee_id,work_date,shift_code) VALUES($1,$2,$3,'pending',$4,$5,$6,$7) RETURNING id::text,assignment_id::text,to_employee_id::text,reason,status,requested_by::text,decided_by::text,decided_at,created_at,from_employee_id::text,work_date,shift_code`, s.AssignmentID, s.ToEmployeeID, s.Reason, s.RequestedBy, s.FromEmployeeID, s.WorkDate, s.ShiftCode).Scan(&s.ID, &s.AssignmentID, &s.ToEmployeeID, &s.Reason, &s.Status, &s.RequestedBy, &s.DecidedBy, &s.DecidedAt, &s.CreatedAt, &s.FromEmployeeID, &s.WorkDate, &s.ShiftCode)
	return s, mapError(e)
}
func (r *Repository) HasPendingSwap(ctx context.Context, id string) (bool, error) {
	var ok bool
	e := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM roster_swaps WHERE assignment_id=$1 AND status='pending')`, id).Scan(&ok)
	return ok, e
}
func (r *Repository) ListSwaps(ctx context.Context, y, m int, status string) ([]roster.Swap, error) {
	start := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	rows, e := r.pool.Query(ctx, `SELECT s.id::text,s.assignment_id::text,s.to_employee_id::text,s.reason,s.status,s.requested_by::text,s.decided_by::text,s.decided_at,s.created_at,s.from_employee_id::text,s.work_date,s.shift_code FROM roster_swaps s JOIN roster_assignments a ON a.id=s.assignment_id WHERE a.work_date >= $1 AND a.work_date < $2 AND ($3='' OR s.status=$3) ORDER BY s.created_at DESC`, start, end, status)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []roster.Swap{}
	for rows.Next() {
		var s roster.Swap
		if e = rows.Scan(&s.ID, &s.AssignmentID, &s.ToEmployeeID, &s.Reason, &s.Status, &s.RequestedBy, &s.DecidedBy, &s.DecidedAt, &s.CreatedAt, &s.FromEmployeeID, &s.WorkDate, &s.ShiftCode); e != nil {
			return nil, e
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func (r *Repository) DecideSwap(ctx context.Context, id, by, status string) error {
	tag, e := r.pool.Exec(ctx, `UPDATE roster_swaps SET status=$3,decided_by=$2,decided_at=now() WHERE id=$1 AND status='pending'`, id, by, status)
	if e != nil {
		return mapError(e)
	}
	if tag.RowsAffected() == 0 {
		return roster.ErrSwapNotPending
	}
	return nil
}
func (r *Repository) ApplySwap(ctx context.Context, id, approver string) error {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var assignmentID, to, snapshotEmployee, snapshotShift string
	var snapshotDate time.Time
	var status string
	e = tx.QueryRow(ctx, `SELECT assignment_id::text,to_employee_id::text,status,from_employee_id::text,work_date,shift_code FROM roster_swaps WHERE id=$1 FOR UPDATE`, id).Scan(&assignmentID, &to, &status, &snapshotEmployee, &snapshotDate, &snapshotShift)
	if e != nil {
		return mapError(e)
	}
	if status != "pending" {
		return roster.ErrSwapNotPending
	}
	if _, e = tx.Exec(ctx, `SET CONSTRAINTS roster_assignments_work_date_employee_id_key DEFERRED`); e != nil {
		return e
	}
	var from string
	var date time.Time
	e = tx.QueryRow(ctx, `SELECT employee_id::text,work_date FROM roster_assignments WHERE id=$1 FOR UPDATE`, assignmentID).Scan(&from, &date)
	if e != nil {
		return mapError(e)
	}
	var shift string
	if e = tx.QueryRow(ctx, `SELECT shift_code FROM roster_assignments WHERE id=$1`, assignmentID).Scan(&shift); e != nil {
		return e
	}
	if from != snapshotEmployee || !date.Equal(snapshotDate) || shift != snapshotShift {
		return roster.ErrSwapStale
	}
	var target string
	e = tx.QueryRow(ctx, `SELECT id::text FROM roster_assignments WHERE work_date=$1 AND employee_id=$2 FOR UPDATE`, date, to).Scan(&target)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if target != "" {
		if _, e = tx.Exec(ctx, `UPDATE roster_assignments SET employee_id=$2,updated_at=now() WHERE id=$1`, target, from); e != nil {
			return mapError(e)
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE roster_assignments SET employee_id=$2,updated_at=now() WHERE id=$1`, assignmentID, to); e != nil {
		return mapError(e)
	}
	if _, e = tx.Exec(ctx, `UPDATE roster_swaps SET status='approved',decided_by=$2,decided_at=now() WHERE id=$1`, id, approver); e != nil {
		return mapError(e)
	}
	return mapError(tx.Commit(ctx))
}
func (r *Repository) Month(ctx context.Context, y, m int) ([]roster.Assignment, []roster.OffDay, []roster.ShiftType, error) {
	start := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	as := []roster.Assignment{}
	rows, e := r.pool.Query(ctx, `SELECT id::text,employee_id::text,shift_code,work_date FROM roster_assignments WHERE work_date >= $1 AND work_date < $2 ORDER BY work_date,shift_code`, start, end)
	if e != nil {
		return nil, nil, nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var a roster.Assignment
		if e = rows.Scan(&a.ID, &a.EmployeeID, &a.ShiftCode, &a.Date); e != nil {
			return nil, nil, nil, e
		}
		as = append(as, a)
	}
	if e = rows.Err(); e != nil {
		return nil, nil, nil, e
	}
	o := []roster.OffDay{}
	rows, e = r.pool.Query(ctx, `SELECT id::text,employee_id::text,work_date,kind,note FROM roster_off_days WHERE work_date >= $1 AND work_date < $2 ORDER BY work_date,employee_id`, start, end)
	if e != nil {
		return nil, nil, nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var x roster.OffDay
		if e = rows.Scan(&x.ID, &x.EmployeeID, &x.Date, &x.Kind, &x.Note); e != nil {
			return nil, nil, nil, e
		}
		o = append(o, x)
	}
	if e = rows.Err(); e != nil {
		return nil, nil, nil, e
	}
	t := []roster.ShiftType{}
	rows, e = r.pool.Query(ctx, `SELECT code,name,start_time,end_time,comp_hours::float8,counts_as_shift FROM roster_shift_types ORDER BY code`)
	if e != nil {
		return nil, nil, nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var x roster.ShiftType
		if e = rows.Scan(&x.Code, &x.Name, &x.StartTime, &x.EndTime, &x.CompHours, &x.CountsAsShift); e != nil {
			return nil, nil, nil, e
		}
		t = append(t, x)
	}
	return as, o, t, rows.Err()
}
func (r *Repository) SetAssignment(ctx context.Context, a roster.Assignment) error {
	for attempt := 0; attempt < 2; attempt++ {
		tx, e := r.pool.Begin(ctx)
		if e != nil {
			return e
		}
		var id string
		e = tx.QueryRow(ctx, `UPDATE roster_assignments SET shift_code=$3,updated_at=now() WHERE work_date=$1 AND employee_id=$2 RETURNING id::text`, a.Date, a.EmployeeID, a.ShiftCode).Scan(&id)
		if errors.Is(e, pgx.ErrNoRows) {
			e = tx.QueryRow(ctx, `INSERT INTO roster_assignments(work_date,employee_id,shift_code) VALUES($1,$2,$3) RETURNING id::text`, a.Date, a.EmployeeID, a.ShiftCode).Scan(&id)
		}
		if e == nil {
			e = tx.Commit(ctx)
		} else {
			_ = tx.Rollback(ctx)
		}
		if e == nil {
			a.ID = id
			return nil
		}
		var p *pgconn.PgError
		if attempt == 0 && errors.As(e, &p) && p.Code == "23505" && p.ConstraintName == "roster_assignments_work_date_employee_id_key" {
			continue
		}
		return mapError(e)
	}
	return roster.ErrEmployeeBusy
}

// ReplaceMonth swaps every assignment in [from, to] for as in one transaction.
func (r *Repository) ReplaceMonth(ctx context.Context, from, to time.Time, as []roster.Assignment) error {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `DELETE FROM roster_assignments WHERE work_date >= $1 AND work_date <= $2`, from, to); e != nil {
		return replaceError(e)
	}
	for _, a := range as {
		if _, e = tx.Exec(ctx, `INSERT INTO roster_assignments(work_date,employee_id,shift_code) VALUES($1,$2,$3)`, a.Date, a.EmployeeID, a.ShiftCode); e != nil {
			return replaceError(e)
		}
	}
	return tx.Commit(ctx)
}

// replaceError reports swap requests that still reference the replaced assignments.
func replaceError(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) && p.Code == "23503" {
		return roster.ErrHasSwaps
	}
	return mapError(e)
}
func (r *Repository) ClearAssignment(ctx context.Context, d time.Time, id string) error {
	return r.remove(ctx, `DELETE FROM roster_assignments WHERE work_date=$1 AND employee_id=$2`, d, id)
}
func (r *Repository) AddOffDay(ctx context.Context, o roster.OffDay) error {
	return mapError(r.pool.QueryRow(ctx, `INSERT INTO roster_off_days(employee_id,work_date,kind,note) VALUES($1,$2,$3,$4) RETURNING id`, o.EmployeeID, o.Date, o.Kind, o.Note).Scan(&o.ID))
}
func (r *Repository) RemoveOffDay(ctx context.Context, d time.Time, id string) error {
	return r.remove(ctx, `DELETE FROM roster_off_days WHERE work_date=$1 AND employee_id=$2`, d, id)
}
func (r *Repository) remove(ctx context.Context, q string, d time.Time, id string) error {
	tag, e := r.pool.Exec(ctx, q, d, id)
	if e != nil {
		return mapError(e)
	}
	if tag.RowsAffected() == 0 {
		return roster.ErrNotFound
	}
	return nil
}
func mapError(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return roster.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.ConstraintName {
		case "roster_assignments_work_date_shift_code_key":
			return roster.ErrSlotTaken
		case "roster_assignments_work_date_employee_id_key":
			return roster.ErrEmployeeBusy
		case "roster_off_days_employee_id_work_date_key":
			return roster.ErrNotFound
		case "roster_swaps_one_pending_assignment_key":
			return roster.ErrSwapPendingExists
		}
	}
	return fmt.Errorf("roster postgres: %w", e)
}
