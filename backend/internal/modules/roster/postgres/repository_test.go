package postgres

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/roster"
	"testing"
)

func TestMapError(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{{"slot", &pgconn.PgError{ConstraintName: "roster_assignments_work_date_shift_code_key"}, roster.ErrSlotTaken}, {"employee busy", &pgconn.PgError{ConstraintName: "roster_assignments_work_date_employee_id_key"}, roster.ErrEmployeeBusy}, {"missing", &pgconn.PgError{ConstraintName: "roster_off_days_employee_id_work_date_key"}, roster.ErrNotFound}, {"pending swap", &pgconn.PgError{ConstraintName: "roster_swaps_one_pending_assignment_key"}, roster.ErrSwapPendingExists}} {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(mapError(tc.err), tc.want) {
				t.Fatalf("mapError=%v", mapError(tc.err))
			}
		})
	}
}
