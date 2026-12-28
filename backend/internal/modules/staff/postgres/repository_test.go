package postgres

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/staff"
	"testing"
)

func TestMapError(t *testing.T) {
	for _, tc := range []struct {
		in   error
		want error
	}{{pgx.ErrNoRows, staff.ErrNotFound}, {&pgconn.PgError{Code: "23505", ConstraintName: "staff_employees_hr_code_key"}, staff.ErrHRCodeExists}, {&pgconn.PgError{Code: "23505", ConstraintName: "staff_employees_short_name_lower_key"}, staff.ErrShortNameExists}} {
		if !errors.Is(mapError(tc.in), tc.want) {
			t.Errorf("mapError(%v)=%v want %v", tc.in, mapError(tc.in), tc.want)
		}
	}
}
