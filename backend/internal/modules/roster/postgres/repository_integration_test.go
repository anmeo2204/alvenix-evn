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
	"golang-core/backend/internal/modules/roster"
)

func rosterSchema(t *testing.T) (context.Context, *pgxpool.Pool) {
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
	schema := `"roster_test_` + strings.ToLower(rand.Text()) + `"`
	if _, e = a.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal("schema creation failed")
	}
	t.Cleanup(func() {
		if _, x := a.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); x != nil {
			t.Error("schema cleanup failed")
		}
	})
	c = c.Copy()
	c.ConnConfig.RuntimeParams["search_path"] = schema
	p, e := pgxpool.NewWithConfig(ctx, c)
	if e != nil {
		t.Fatal("scoped pool failed")
	}
	t.Cleanup(p.Close)
	paths := []string{"../../../../migrations/20261109000100_identity.sql", "../../../../migrations/20261203000100_roster.sql", "../../../../migrations/20261203000200_roster_swap_snapshot.sql", "../../../../migrations/20261203000300_roster_assignments_deferrable.sql", "../../../../migrations/20261203000400_roster_swaps_fix.sql"}
	for _, path := range paths {
		b, x := os.ReadFile(path)
		if x != nil {
			t.Fatal("cannot read migration")
		}
		up, _, _ := strings.Cut(string(b), "-- +goose Down")
		if _, x = p.Exec(ctx, strings.Replace(up, "-- +goose Up", "", 1)); x != nil {
			t.Fatalf("migration Up %s: %v", path, x)
		}
	}
	return ctx, p
}

func TestRepositoryPostgres(t *testing.T) {
	c, p := rosterSchema(t)
	r := New(p)
	var shiftCount int
	if e := p.QueryRow(c, `SELECT count(*) FROM roster_shift_types`).Scan(&shiftCount); e != nil || shiftCount != 4 {
		t.Fatalf("seed shifts: %d %v", shiftCount, e)
	}
	e1 := "10000000-0000-0000-0000-000000000001"
	e2 := "10000000-0000-0000-0000-000000000002"
	e3 := "10000000-0000-0000-0000-000000000003"
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for _, a := range []roster.Assignment{{EmployeeID: e1, ShiftCode: "C11", Date: day}, {EmployeeID: e2, ShiftCode: "C22", Date: day}, {EmployeeID: e3, ShiftCode: "HC", Date: day}} {
		if x := r.SetAssignment(c, a); x != nil {
			t.Fatal(x)
		}
	}
	if x := r.SetAssignment(c, roster.Assignment{EmployeeID: e1, ShiftCode: "C33", Date: day}); x != nil {
		t.Fatalf("same employee shift update: %v", x)
	}
	if x := r.SetAssignment(c, roster.Assignment{EmployeeID: "10000000-0000-0000-0000-000000000004", ShiftCode: "C22", Date: day}); !errors.Is(x, roster.ErrSlotTaken) {
		t.Fatalf("shift unique: %v", x)
	}
	var concurrent sync.WaitGroup
	concurrent.Add(2)
	concurrentErrors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			defer concurrent.Done()
			concurrentErrors <- r.SetAssignment(c, roster.Assignment{EmployeeID: "10000000-0000-0000-0000-000000000005", ShiftCode: "HC", Date: day.AddDate(0, 0, 2)})
		}()
	}
	concurrent.Wait()
	close(concurrentErrors)
	for x := range concurrentErrors {
		if x != nil {
			t.Fatalf("concurrent assignment: %v", x)
		}
	}
	if x := r.SetAssignment(c, roster.Assignment{EmployeeID: e1, ShiftCode: "C33", Date: day.AddDate(0, 0, 1)}); x != nil {
		t.Fatalf("next date slot should work: %v", x)
	}
	if x := r.AddOffDay(c, roster.OffDay{EmployeeID: e1, Date: day, Kind: "leave", Note: "leave"}); x != nil {
		t.Fatal(x)
	}
	if x := r.AddOffDay(c, roster.OffDay{EmployeeID: e1, Date: day, Kind: "comp"}); x == nil {
		t.Fatal("off day unique constraint missing")
	}
	as, offs, types, x := r.Month(c, 2026, 12)
	if x != nil || len(as) != 5 || len(offs) != 1 || len(types) != 4 {
		t.Fatalf("Month: %d %d %d %v", len(as), len(offs), len(types), x)
	}
	listed, x := r.ListAssignments(c, day, day)
	if x != nil || len(listed) != 3 {
		t.Fatalf("ListAssignments: %d %v", len(listed), x)
	}
	// A pending swap moves the assignment to an employee with no assignment that day.
	aid := listed[0].ID
	sw, x := r.CreateSwap(c, roster.Swap{AssignmentID: aid, FromEmployeeID: listed[0].EmployeeID, ToEmployeeID: "10000000-0000-0000-0000-000000000005", WorkDate: day, ShiftCode: listed[0].ShiftCode, Reason: "move", RequestedBy: "10000000-0000-0000-0000-000000000006"})
	if x != nil {
		t.Fatal(x)
	}
	if x = r.ApplySwap(c, sw.ID, "bad-uuid"); x == nil {
		t.Fatal("expected mid-transaction failure")
	}
	still, x := r.AssignmentByID(c, aid)
	if x != nil || still.EmployeeID != listed[0].EmployeeID {
		t.Fatalf("rollback failed: %+v %v", still, x)
	}
	if x = r.ApplySwap(c, sw.ID, "10000000-0000-0000-0000-000000000007"); x != nil {
		t.Fatal(x)
	}
	moved, x := r.AssignmentByID(c, aid)
	if x != nil || moved.EmployeeID == listed[0].EmployeeID {
		t.Fatalf("move failed: %+v %v", moved, x)
	}
	// Two assignments on the same date swap employees under the deferrable constraint.
	ids := []string{}
	for _, a := range listed[:2] {
		ids = append(ids, a.ID)
	}
	first, x := r.AssignmentByID(c, ids[0])
	if x != nil {
		t.Fatal(x)
	}
	second, x := r.AssignmentByID(c, ids[1])
	if x != nil {
		t.Fatal(x)
	}
	s2, x := r.CreateSwap(c, roster.Swap{AssignmentID: ids[0], FromEmployeeID: first.EmployeeID, ToEmployeeID: second.EmployeeID, WorkDate: day, ShiftCode: first.ShiftCode, Reason: "exchange", RequestedBy: "10000000-0000-0000-0000-000000000006"})
	if x != nil {
		t.Fatal(x)
	}
	if x = r.ApplySwap(c, s2.ID, "10000000-0000-0000-0000-000000000007"); x != nil {
		t.Fatalf("deferrable swap: %v", x)
	}
	// Snapshot columns retain the original assignment facts.
	var snap string
	if x = p.QueryRow(c, `SELECT from_employee_id::text||':'||shift_code FROM roster_swaps WHERE id=$1`, s2.ID).Scan(&snap); x != nil || !strings.Contains(snap, listed[0].ShiftCode) {
		t.Fatalf("snapshot: %q %v", snap, x)
	}
	// Partial unique index permits only one pending request per assignment.
	base, x := r.AssignmentByID(c, ids[1])
	if x != nil {
		t.Fatal(x)
	}
	pending, x := r.CreateSwap(c, roster.Swap{AssignmentID: base.ID, FromEmployeeID: base.EmployeeID, ToEmployeeID: "10000000-0000-0000-0000-000000000005", WorkDate: day, ShiftCode: base.ShiftCode, Reason: "first", RequestedBy: "10000000-0000-0000-0000-000000000006"})
	if x != nil {
		t.Fatal(x)
	}
	if _, x = r.CreateSwap(c, roster.Swap{AssignmentID: base.ID, FromEmployeeID: base.EmployeeID, ToEmployeeID: e3, WorkDate: day, ShiftCode: base.ShiftCode, Reason: "second", RequestedBy: "10000000-0000-0000-0000-000000000006"}); !errors.Is(x, roster.ErrSwapPendingExists) {
		t.Fatalf("pending unique: %v", x)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- r.ApplySwap(c, pending.ID, "10000000-0000-0000-0000-000000000007") }()
	}
	wg.Wait()
	close(results)
	success := 0
	for x := range results {
		if x == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("concurrent approve successes=%d", success)
	}
	paths := []string{"../../../../migrations/20261203000400_roster_swaps_fix.sql", "../../../../migrations/20261203000300_roster_assignments_deferrable.sql", "../../../../migrations/20261203000200_roster_swap_snapshot.sql", "../../../../migrations/20261203000100_roster.sql"}
	for _, path := range paths {
		b, z := os.ReadFile(path)
		if z != nil {
			t.Fatal("cannot read migration")
		}
		_, down, _ := strings.Cut(string(b), "-- +goose Down")
		if _, z = p.Exec(c, down); z != nil {
			t.Fatalf("Down %s: %v", path, z)
		}
	}
	for _, path := range []string{"../../../../migrations/20261203000100_roster.sql", "../../../../migrations/20261203000200_roster_swap_snapshot.sql", "../../../../migrations/20261203000300_roster_assignments_deferrable.sql", "../../../../migrations/20261203000400_roster_swaps_fix.sql"} {
		b, z := os.ReadFile(path)
		if z != nil {
			t.Fatal("cannot read migration")
		}
		up, _, _ := strings.Cut(string(b), "-- +goose Down")
		if _, z = p.Exec(c, strings.Replace(up, "-- +goose Up", "", 1)); z != nil {
			t.Fatalf("Up after Down %s: %v", path, z)
		}
	}
}
