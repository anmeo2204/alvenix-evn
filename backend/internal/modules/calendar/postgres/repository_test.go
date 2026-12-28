package postgres

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/calendar"
	"testing"
)

func TestMapConstraintErrors(t *testing.T) {
	tests := []struct {
		name string
		in   error
		want error
	}{{"holiday unique", &pgconn.PgError{Code: "23505", ConstraintName: "calendar_holidays_day_key"}, calendar.ErrHolidayExists}, {"not found", pgx.ErrNoRows, nil}, {"other unique", &pgconn.PgError{Code: "23505", ConstraintName: "other_key"}, nil}}
	for _, tt := range tests {
		got := mapErr(tt.in)
		if tt.want != nil && !errors.Is(got, tt.want) {
			t.Errorf("%s: %v", tt.name, got)
		}
		if tt.want == nil && got == nil {
			t.Errorf("%s unexpectedly mapped to nil", tt.name)
		}
	}
}
