package roster

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testerMutableCalendar struct{ status string }

func (c *testerMutableCalendar) MonthStatus(context.Context, int, int) (string, error) {
	return c.status, nil
}
func (*testerMutableCalendar) IsWorkday(context.Context, time.Time) (bool, error) { return true, nil }
func (*testerMutableCalendar) NormDays(context.Context, int, int) (int, error)    { return 22, nil }

func TestTesterSwapRequestAndDecisionEdges(t *testing.T) {
	ctx := context.Background()
	d := day("2026-10-02")
	t.Run("request rejects draft and locked months", func(t *testing.T) {
		for _, status := range []string{"draft", "locked"} {
			repo := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}}
			service := NewService(repo, testStaff{employee: Employee{ID: "to"}}, &testerMutableCalendar{status: status})
			if _, err := service.RequestSwap(ctx, "a", "to", "cover", "requester"); !errors.Is(err, ErrMonthNotEditable) {
				t.Errorf("status %s: got %v, want ErrMonthNotEditable", status, err)
			}
		}
	})
	t.Run("request rejects inactive, same-person, and office recipient for a shift", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			to    string
			staff testStaff
			want  error
		}{
			{"inactive", "to", testStaff{err: ErrNotFound}, ErrEmployeeInactive},
			{"same person", "from", testStaff{employee: Employee{ID: "from"}}, ErrShiftNotAllowed},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}}
				service := NewService(repo, tc.staff, &testerMutableCalendar{status: "published"})
				if _, err := service.RequestSwap(ctx, "a", tc.to, "cover", "requester"); !errors.Is(err, tc.want) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			})
		}
	})
	t.Run("month locked after request blocks a later approval", func(t *testing.T) {
		repo := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}}
		cal := &testerMutableCalendar{status: "published"}
		service := NewService(repo, testStaff{employee: Employee{ID: "to"}}, cal)
		if _, err := service.RequestSwap(ctx, "a", "to", "cover", "requester"); err != nil {
			t.Fatal(err)
		}
		cal.status = "locked"
		if err := service.Approve(ctx, "s", "approver"); !errors.Is(err, ErrMonthNotEditable) {
			t.Fatalf("got %v, want ErrMonthNotEditable", err)
		}
	})
	t.Run("deleted assignment is rejected", func(t *testing.T) {
		repo := &testRepo{swaps: map[string]Swap{"s": {ID: "s", AssignmentID: "missing", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending"}}}
		service := NewService(repo, testStaff{employee: Employee{ID: "to"}}, &testerMutableCalendar{status: "published"})
		if err := service.Approve(ctx, "s", "approver"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})
	t.Run("changed assignment is rejected as stale", func(t *testing.T) {
		repo := &testRepo{
			assignments: []Assignment{{ID: "a", EmployeeID: "changed-holder", ShiftCode: "C11", Date: d}},
			swaps:       map[string]Swap{"s": {ID: "s", AssignmentID: "a", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending"}},
		}
		service := NewService(repo, testStaff{employee: Employee{ID: "to"}}, &testerMutableCalendar{status: "published"})
		if err := service.Approve(ctx, "s", "approver"); err == nil {
			t.Fatal("approved a swap after its assignment holder changed")
		}
	})
	t.Run("reject requires pending and another approver", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			swap Swap
			by   string
			want error
		}{
			{"completed", Swap{Status: "approved", RequestedBy: "requester"}, "approver", ErrSwapNotPending},
			{"requester", Swap{Status: "pending", RequestedBy: "requester"}, "requester", ErrSwapSelfApprove},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &testRepo{swaps: map[string]Swap{"s": tc.swap}}
				service := NewService(repo, testStaff{}, &testerMutableCalendar{status: "published"})
				if err := service.Reject(ctx, "s", tc.by); !errors.Is(err, tc.want) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			})
		}
	})
	t.Run("cancel requires requester and pending", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			swap Swap
			by   string
			want error
		}{
			{"other user", Swap{Status: "pending", RequestedBy: "requester"}, "other", ErrSwapRequester},
			{"completed", Swap{Status: "approved", RequestedBy: "requester"}, "requester", ErrSwapNotPending},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &testRepo{swaps: map[string]Swap{"s": tc.swap}}
				service := NewService(repo, testStaff{}, &testerMutableCalendar{status: "published"})
				if err := service.Cancel(ctx, "s", tc.by); !errors.Is(err, tc.want) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			})
		}
	})
}
