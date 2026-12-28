package roster

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testerChangingStaff struct{}

func (testerChangingStaff) ByID(context.Context, string, time.Time) (Employee, error) {
	return Employee{ID: "to"}, nil
}
func (testerChangingStaff) ActiveOn(context.Context, time.Time) ([]Employee, error) {
	return []Employee{{ID: "from"}}, nil
}

func TestTesterSwapSnapshotAndSequentialEdges(t *testing.T) {
	ctx := context.Background()
	d := day("2026-10-02")
	t.Run("wrong shift snapshot is rejected", func(t *testing.T) {
		repo := &testRepo{
			assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}},
			swaps:       map[string]Swap{"s": {ID: "s", AssignmentID: "a", FromEmployeeID: "from", WorkDate: d, ShiftCode: "C22", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending"}},
		}
		service := NewService(repo, testStaff{employee: Employee{ID: "to"}}, testCal{status: "published", workday: true})
		if err := service.Approve(ctx, "s", "approver"); !errors.Is(err, ErrSwapStale) {
			t.Fatalf("got %v, want ErrSwapStale", err)
		}
	})
	t.Run("a second swap can be requested after the first is approved", func(t *testing.T) {
		repo := &testRepo{
			assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}},
			swaps:       map[string]Swap{"s": {ID: "s", AssignmentID: "a", FromEmployeeID: "from", WorkDate: d, ShiftCode: "C11", ToEmployeeID: "to", RequestedBy: "requester", Status: "pending"}},
		}
		first := NewService(repo, testStaff{employee: Employee{ID: "to"}}, testCal{status: "published", workday: true})
		if err := first.Approve(ctx, "s", "approver"); err != nil {
			t.Fatal(err)
		}
		second := NewService(repo, testStaff{employee: Employee{ID: "from"}}, testCal{status: "published", workday: true})
		if _, err := second.RequestSwap(ctx, "a", "from", "swap back", "another-requester"); err != nil {
			t.Fatalf("second request: %v", err)
		}
	})
	t.Run("recipient inactive by the assignment date before approval is rejected", func(t *testing.T) {
		repo := &testRepo{assignments: []Assignment{{ID: "a", EmployeeID: "from", ShiftCode: "C11", Date: d}}}
		service := NewService(repo, testerChangingStaff{}, &testerMutableCalendar{status: "published"})
		if _, err := service.RequestSwap(ctx, "a", "to", "cover", "requester"); err != nil {
			t.Fatal(err)
		}
		if err := service.Approve(ctx, "s", "approver"); !errors.Is(err, ErrEmployeeInactive) {
			t.Fatalf("got %v, want ErrEmployeeInactive", err)
		}
	})
}
