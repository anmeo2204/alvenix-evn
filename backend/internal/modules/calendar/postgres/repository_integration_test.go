package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/calendar"
)

func calendarSchema(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	u := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if u == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	c, e := pgxpool.ParseConfig(u)
	if e != nil {
		t.Fatal("invalid test database configuration (details hidden)")
	}
	local := func(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "::1" }
	if c.ConnConfig.Database != "golang_core_test" || !local(c.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test")
	}
	for _, f := range c.ConnConfig.Fallbacks {
		if !local(f.Host) {
			t.Fatal("non-local fallback refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	t.Cleanup(cancel)
	c.ConnConfig.ConnectTimeout = 3 * time.Second
	a, e := pgxpool.NewWithConfig(ctx, c)
	if e != nil {
		t.Fatal("test pool failed")
	}
	t.Cleanup(a.Close)
	if e = a.Ping(ctx); e != nil {
		t.Fatal("test database connection failed (details hidden)")
	}
	s := `"calendar_test_` + strings.ToLower(rand.Text()) + `"`
	if _, e = a.Exec(ctx, "CREATE SCHEMA "+s); e != nil {
		t.Fatal("test schema creation failed")
	}
	t.Cleanup(func() {
		if _, x := a.Exec(context.Background(), "DROP SCHEMA "+s+" CASCADE"); x != nil {
			t.Error("test schema cleanup failed")
		}
	})
	c = c.Copy()
	c.ConnConfig.RuntimeParams["search_path"] = s
	p, e := pgxpool.NewWithConfig(ctx, c)
	if e != nil {
		t.Fatal("scoped pool failed")
	}
	t.Cleanup(p.Close)
	for _, path := range []string{"../../../../migrations/20261109000100_identity.sql", "../../../../migrations/20261202000100_calendar.sql", "../../../../migrations/20261205000100_calendar_holiday_kind.sql"} {
		b, x := os.ReadFile(path)
		if x != nil {
			t.Fatal("cannot read migration")
		}
		up, _, _ := strings.Cut(string(b), "-- +goose Down")
		if _, x = p.Exec(ctx, strings.Replace(up, "-- +goose Up", "", 1)); x != nil {
			t.Fatalf("migration Up failed (%s): %v", path, x)
		}
	}
	return ctx, p
}

func TestRepositoryPostgres(t *testing.T) {
	c, p := calendarSchema(t)
	r := New(p)
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h, e := r.CreateHoliday(c, calendar.Holiday{Day: d, Label: "New Year", Kind: "off"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.CreateHoliday(c, calendar.Holiday{Day: d, Label: "Duplicate", Kind: "off"}); !errors.Is(e, calendar.ErrHolidayExists) {
		t.Fatalf("holiday unique: %v", e)
	}
	if _, e = p.Exec(c, `INSERT INTO calendar_months(year,month,norm_days) VALUES(2026,13,1)`); e == nil {
		t.Fatal("month check accepted 13")
	}
	if _, e = p.Exec(c, `INSERT INTO calendar_months(year,month,norm_days,status) VALUES(2026,2,1,'invalid')`); e == nil {
		t.Fatal("status check accepted invalid value")
	}
	s := calendar.NewService(r)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, x := s.GetOrCreate(c, 2026, 2); errs <- x }()
	}
	wg.Wait()
	close(errs)
	for x := range errs {
		if x != nil {
			t.Fatal(x)
		}
	}
	if n := queryCalendarInt(t, c, p); n != 1 {
		t.Fatalf("concurrent GetOrCreate rows=%d", n)
	}
	m, e := r.GetMonth(c, 2026, 2)
	if e != nil || m.Status != calendar.Draft {
		t.Fatalf("month: %+v %v", m, e)
	}
	if e = r.Transition(c, 2026, 2, calendar.Month{Status: calendar.Published}); e != nil {
		t.Fatal(e)
	}
	if e = r.Transition(c, 2026, 2, calendar.Month{Status: calendar.Locked}); e != nil {
		t.Fatal(e)
	}
	mig, _ := os.ReadFile("../../../../migrations/20261202000100_calendar.sql")
	_, down, _ := strings.Cut(string(mig), "-- +goose Down")
	if _, e = p.Exec(c, down); e != nil {
		t.Fatalf("Down: %v", e)
	}
	up, _, _ := strings.Cut(string(mig), "-- +goose Down")
	if _, e = p.Exec(c, strings.Replace(up, "-- +goose Up", "", 1)); e != nil {
		t.Fatalf("Up after Down: %v", e)
	}
	_ = h
}

func queryCalendarInt(t *testing.T, c context.Context, p *pgxpool.Pool) int {
	t.Helper()
	var n int
	if e := p.QueryRow(c, `SELECT count(*) FROM calendar_months WHERE year=2026 AND month=2`).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
