package roster

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testRepo struct {
	assignments []Assignment
	prev        []Assignment
	offs        []OffDay
	swaps       map[string]Swap
}

func (r *testRepo) ListAssignments(context.Context, time.Time, time.Time) ([]Assignment, error) {
	return r.prev, nil
}

func (r *testRepo) Month(context.Context, int, int) ([]Assignment, []OffDay, []ShiftType, error) {
	return r.assignments, r.offs, nil, nil
}
func (r *testRepo) SetAssignment(_ context.Context, a Assignment) error {
	r.assignments = append(r.assignments, a)
	return nil
}
func (r *testRepo) ClearAssignment(context.Context, time.Time, string) error { return nil }
func (r *testRepo) AddOffDay(_ context.Context, o OffDay) error {
	r.offs = append(r.offs, o)
	return nil
}
func (r *testRepo) RemoveOffDay(context.Context, time.Time, string) error { return nil }
func (r *testRepo) AssignmentByID(_ context.Context, id string) (Assignment, error) {
	for _, a := range r.assignments {
		if a.ID == id {
			return a, nil
		}
	}
	return Assignment{}, ErrNotFound
}
func (r *testRepo) SwapByID(_ context.Context, id string) (Swap, error) {
	x, ok := r.swaps[id]
	if !ok {
		return Swap{}, ErrNotFound
	}
	return x, nil
}
func (r *testRepo) CreateSwap(_ context.Context, x Swap) (Swap, error) {
	x.ID = "s"
	if r.swaps == nil {
		r.swaps = map[string]Swap{}
	}
	r.swaps[x.ID] = x
	return x, nil
}
func (r *testRepo) ListSwaps(_ context.Context, _ int, _ int, _ string) ([]Swap, error) {
	return nil, nil
}
func (r *testRepo) HasPendingSwap(_ context.Context, id string) (bool, error) {
	for _, x := range r.swaps {
		if x.AssignmentID == id && x.Status == "pending" {
			return true, nil
		}
	}
	return false, nil
}
func (r *testRepo) ApplySwap(_ context.Context, id, by string) error {
	x := r.swaps[id]
	for i := range r.assignments {
		if r.assignments[i].ID == x.AssignmentID {
			for j := range r.assignments {
				if r.assignments[j].Date.Equal(r.assignments[i].Date) && r.assignments[j].EmployeeID == x.ToEmployeeID {
					r.assignments[j].EmployeeID = r.assignments[i].EmployeeID
				}
			}
			r.assignments[i].EmployeeID = x.ToEmployeeID
		}
	}
	x.Status = "approved"
	r.swaps[id] = x
	return nil
}
func (r *testRepo) DecideSwap(_ context.Context, id, by, status string) error {
	x := r.swaps[id]
	if x.Status != "pending" {
		return ErrSwapNotPending
	}
	x.Status = status
	r.swaps[id] = x
	return nil
}

type testStaff struct {
	employee Employee
	err      error
}

func (s testStaff) ActiveOn(context.Context, time.Time) ([]Employee, error) {
	return []Employee{s.employee}, nil
}
func (s testStaff) ByID(context.Context, string, time.Time) (Employee, error) {
	return s.employee, s.err
}

type testCal struct {
	status  string
	workday bool
}

func (c testCal) MonthStatus(context.Context, int, int) (string, error) { return c.status, nil }
func (c testCal) IsWorkday(context.Context, time.Time) (bool, error)    { return c.workday, nil }
func (testCal) NormDays(context.Context, int, int) (int, error)         { return 22, nil }
func TestSetAssignmentGuards(t *testing.T) {
	d := day("2026-10-01")
	cases := []struct {
		name  string
		staff testStaff
		cal   testCal
		repo  *testRepo
		code  string
		want  error
	}{
		{"inactive", testStaff{err: ErrNotFound}, testCal{"draft", true}, &testRepo{}, "C11", ErrEmployeeInactive},
		{"offday", testStaff{employee: Employee{ID: "e"}}, testCal{"draft", true}, &testRepo{offs: []OffDay{{EmployeeID: "e", Date: d}}}, "C11", ErrOffDay},
		{"taken", testStaff{employee: Employee{ID: "e"}}, testCal{"draft", true}, &testRepo{assignments: []Assignment{{EmployeeID: "x", ShiftCode: "C11", Date: d}}}, "C11", ErrSlotTaken},
		{"closed", testStaff{employee: Employee{ID: "e"}}, testCal{"published", true}, &testRepo{}, "C11", ErrMonthNotEditable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := NewService(tc.repo, tc.staff, tc.cal).SetAssignment(context.Background(), d, "e", tc.code)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSwapRequestAndDecision(t *testing.T) {
	ctx := context.Background()
	d := day("2026-10-02")
	base := func() (*testRepo, *Service) {
		r := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}, swaps: map[string]Swap{"s": {ID: "s", AssignmentID: "a", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending", FromEmployeeID: "from", WorkDate: d, ShiftCode: "C11"}}}
		return r, NewService(r, testStaff{employee: Employee{ID: "to"}}, testCal{status: "published", workday: true})
	}
	t.Run("request rejects blank reason", func(t *testing.T) {
		r, s := base()
		_, e := s.RequestSwap(ctx, "a", "to", "  ", "requester")
		if !errors.Is(e, ErrShiftNotAllowed) {
			t.Fatalf("got %v", e)
		}
		_ = r
	})
	t.Run("request duplicate pending", func(t *testing.T) {
		r, s := base()
		_, e := s.RequestSwap(ctx, "a", "to", "reason", "requester")
		if !errors.Is(e, ErrSwapPendingExists) {
			t.Fatalf("got %v", e)
		}
		_ = r
	})
	t.Run("stale snapshot is rejected and remains pending", func(t *testing.T) {
		r := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}}
		s := NewService(r, testStaff{employee: Employee{ID: "to"}}, testCal{status: "published", workday: true})
		sw, e := s.RequestSwap(ctx, "a", "to", "reason", "requester")
		if e != nil {
			t.Fatal(e)
		}
		r.assignments[0].EmployeeID = "changed"
		if e = s.Approve(ctx, sw.ID, "approver"); !errors.Is(e, ErrSwapStale) {
			t.Fatalf("got %v", e)
		}
		if r.swaps[sw.ID].Status != "pending" {
			t.Fatalf("status=%s", r.swaps[sw.ID].Status)
		}
	})
	t.Run("request only published", func(t *testing.T) {
		r := &testRepo{}
		s := NewService(r, testStaff{}, testCal{status: "draft"})
		_, e := s.RequestSwap(ctx, "a", "to", "reason", "requester")
		if !errors.Is(e, ErrNotFound) {
			t.Fatalf("got %v", e)
		}
	})
	t.Run("approve transfers assignment", func(t *testing.T) {
		r, s := base()
		if e := s.Approve(ctx, "s", "approver"); e != nil {
			t.Fatal(e)
		}
		if r.assignments[0].EmployeeID != "to" || r.swaps["s"].Status != "approved" {
			t.Fatalf("state %+v %+v", r.assignments, r.swaps)
		}
	})
	t.Run("approve exchanges two assignments", func(t *testing.T) {
		r, s := base()
		r.assignments = append(r.assignments, Assignment{ID: "b", EmployeeID: "to", ShiftCode: "C22", Date: d})
		if e := s.Approve(ctx, "s", "approver"); e != nil {
			t.Fatal(e)
		}
		if r.assignments[0].EmployeeID != "to" || r.assignments[1].EmployeeID != "from" {
			t.Fatalf("assignments=%+v", r.assignments)
		}
	})
	t.Run("requester cannot approve", func(t *testing.T) {
		_, s := base()
		if e := s.Approve(ctx, "s", "requester"); !errors.Is(e, ErrSwapSelfApprove) {
			t.Fatalf("got %v", e)
		}
	})
	t.Run("approve blocks new shift order violation", func(t *testing.T) {
		d1 := day("2026-10-01")
		r := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}, {ID: "x", EmployeeID: "to", ShiftCode: "C22", Date: d1}}, swaps: map[string]Swap{"s": {ID: "s", AssignmentID: "a", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending", FromEmployeeID: "from", WorkDate: d, ShiftCode: "C11"}}}
		s := NewService(r, testStaff{employee: Employee{ID: "to"}}, testCal{status: "published"})
		if e := s.Approve(ctx, "s", "approver"); !errors.Is(e, ErrSwapViolations) {
			t.Fatalf("got %v", e)
		}
	})
	t.Run("cancel only requester pending", func(t *testing.T) {
		r, s := base()
		if e := s.Cancel(ctx, "s", "other"); !errors.Is(e, ErrSwapRequester) {
			t.Fatalf("got %v", e)
		}
		if e := s.Cancel(ctx, "s", "requester"); e != nil {
			t.Fatal(e)
		}
		if r.swaps["s"].Status != "cancelled" {
			t.Fatal(r.swaps)
		}
	})
}
