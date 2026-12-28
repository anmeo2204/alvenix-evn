package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/staff"
)

func staffSchema(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	u := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if u == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	c, err := pgxpool.ParseConfig(u)
	if err != nil {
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
	a, err := pgxpool.NewWithConfig(ctx, c)
	if err != nil {
		t.Fatal("test pool failed")
	}
	t.Cleanup(a.Close)
	if err = a.Ping(ctx); err != nil {
		t.Fatal("test database connection failed (details hidden)")
	}
	s := `"staff_test_` + strings.ToLower(rand.Text()) + `"`
	if _, err = a.Exec(ctx, "CREATE SCHEMA "+s); err != nil {
		t.Fatal("test schema creation failed")
	}
	t.Cleanup(func() {
		if _, e := a.Exec(context.Background(), "DROP SCHEMA "+s+" CASCADE"); e != nil {
			t.Error("test schema cleanup failed")
		}
	})
	c = c.Copy()
	c.ConnConfig.RuntimeParams["search_path"] = s
	p, err := pgxpool.NewWithConfig(ctx, c)
	if err != nil {
		t.Fatal("scoped pool failed")
	}
	t.Cleanup(p.Close)
	for _, path := range []string{"../../../../migrations/20261109000100_identity.sql", "../../../../migrations/20261201000100_staff.sql", "../../../../migrations/20261204000100_staff_drop_kind_dates.sql"} {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal("cannot read migration")
		}
		up, _, _ := strings.Cut(string(b), "-- +goose Down")
		up = strings.Replace(up, "-- +goose Up", "", 1)
		if _, e = p.Exec(ctx, up); e != nil {
			t.Fatalf("migration Up failed (%s): %v", path, e)
		}
	}
	return ctx, p
}

func TestRepositoryPostgres(t *testing.T) {
	c, p := staffSchema(t)
	r := New(p)
	a, e := r.Create(c, staff.Employee{HRCode: "A1", FullName: "Alpha", ShortName: "alpha"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.ByID(c, a.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Create(c, staff.Employee{HRCode: "A1", FullName: "Dup", ShortName: "dup"}); !errors.Is(e, staff.ErrHRCodeExists) {
		t.Fatalf("hr unique: %v", e)
	}
	if _, e = r.Create(c, staff.Employee{HRCode: "A2", FullName: "Dup", ShortName: "ALPHA"}); !errors.Is(e, staff.ErrShortNameExists) {
		t.Fatalf("short unique: %v", e)
	}
	full := "Alpha Updated"
	if _, e = r.Update(c, a.ID, staff.UpdateInput{FullName: &full}); e != nil {
		t.Fatal(e)
	}
	b, e := r.Create(c, staff.Employee{HRCode: "B", FullName: "Beta", ShortName: "beta"})
	if e != nil {
		t.Fatal(e)
	}
	active := true
	got, e := r.List(c, staff.ListParams{Active: &active, Page: 1, PerPage: 1})
	if e != nil || got.Total != 2 || len(got.Items) != 1 {
		t.Fatalf("list/paging: %+v %v", got, e)
	}
	if got, e = r.List(c, staff.ListParams{Q: "Beta", Active: &active, Page: 1, PerPage: 10}); e != nil || got.Total != 1 {
		t.Fatalf("filtered list: %+v %v", got, e)
	}
	if xs, e := r.ByShortNames(c, []string{"ALPHA"}); e != nil || len(xs) != 1 {
		t.Fatalf("case-insensitive lookup: %d %v", len(xs), e)
	}
	if xs, e := r.ListActive(c); e != nil || len(xs) != 2 {
		t.Fatalf("effective date: %d %v", len(xs), e)
	}
	if e = r.Deactivate(c, b.ID); e != nil {
		t.Fatal(e)
	}
	if xs, e := r.ListActive(c); e != nil || len(xs) != 1 {
		t.Fatalf("deactivate: %d %v", len(xs), e)
	}
	mig, _ := os.ReadFile("../../../../migrations/20261204000100_staff_drop_kind_dates.sql")
	_, down, _ := strings.Cut(string(mig), "-- +goose Down")
	if _, e = p.Exec(c, down); e != nil {
		t.Fatalf("Down: %v", e)
	}
	up, _, _ := strings.Cut(string(mig), "-- +goose Down")
	if _, e = p.Exec(c, strings.Replace(up, "-- +goose Up", "", 1)); e != nil {
		t.Fatalf("Up after Down: %v", e)
	}
}
