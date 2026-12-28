package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"golang-core/backend/internal/modules/roster"
)

// Two employees race for the same (date, C11): exactly one wins, the other gets ErrSlotTaken.
func TestTesterConcurrentSlotC11(t *testing.T) {
	c, p := rosterSchema(t)
	r := New(p)
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	ids := []string{"10000000-0000-0000-0000-0000000000a1", "10000000-0000-0000-0000-0000000000a2"}
	errs := make([]error, len(ids))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = r.SetAssignment(c, roster.Assignment{EmployeeID: id, ShiftCode: "C11", Date: day})
		}()
	}
	close(start)
	wg.Wait()
	ok, taken := 0, 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, roster.ErrSlotTaken):
			taken++
		default:
			t.Fatalf("unexpected error: %v", e)
		}
	}
	if ok != 1 || taken != 1 {
		t.Fatalf("ok=%d taken=%d, want 1 and 1 (%v)", ok, taken, errs)
	}
	var n int
	if e := p.QueryRow(c, `SELECT count(*) FROM roster_assignments WHERE work_date=$1 AND shift_code='C11'`, day).Scan(&n); e != nil || n != 1 {
		t.Fatalf("C11 rows = %d, %v; want 1", n, e)
	}
}
