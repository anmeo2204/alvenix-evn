package roster

import (
	"context"
	"errors"
	"testing"
	"time"
)

func testerCodes(vs []Violation) map[string]bool {
	codes := make(map[string]bool, len(vs))
	for _, v := range vs {
		codes[v.Code] = true
	}
	return codes
}

func TestTesterValidateBoundaries(t *testing.T) {
	t.Run("all days in the month require all three slots", func(t *testing.T) {
		for _, tc := range []struct {
			month time.Month
			year  int
			days  int
		}{{time.February, 2023, 28}, {time.February, 2024, 29}, {time.April, 2024, 30}, {time.March, 2024, 31}} {
			assignments := []Assignment{}
			missingDay := tc.days / 2
			for d := 1; d <= tc.days; d++ {
				if d == missingDay {
					continue
				}
				assignments = append(assignments,
					Assignment{EmployeeID: "a", ShiftCode: "C11", Date: time.Date(tc.year, tc.month, d, 0, 0, 0, 0, time.UTC)},
					Assignment{EmployeeID: "b", ShiftCode: "C22", Date: time.Date(tc.year, tc.month, d, 0, 0, 0, 0, time.UTC)},
					Assignment{EmployeeID: "c", ShiftCode: "C33", Date: time.Date(tc.year, tc.month, d, 0, 0, 0, 0, time.UTC)},
				)
			}
			if !testerCodes(ValidateMonth(ValidateInput{Year: tc.year, Month: int(tc.month), Assignments: assignments}))["SLOT_MISSING"] {
				t.Errorf("%s %d: day %d has no assignments but SLOT_MISSING was not reported", tc.month, tc.year, missingDay)
			}
		}
	})

	t.Run("HC after a shift is allowed and ascending shifts are allowed", func(t *testing.T) {
		assignments := []Assignment{
			{EmployeeID: "a", ShiftCode: "C11", Date: day("2026-10-01")},
			{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-02")},
			{EmployeeID: "b", ShiftCode: "C22", Date: day("2026-10-01")},
			{EmployeeID: "b", ShiftCode: "C33", Date: day("2026-10-02")},
		}
		codes := testerCodes(ValidateMonth(ValidateInput{Assignments: assignments, Workdays: map[string]bool{"2026-10-02": true}}))
		if codes["SHIFT_ORDER"] {
			t.Fatal("valid later shift or HC was reported as SHIFT_ORDER")
		}
	})

	t.Run("month boundary is not available to ValidateMonth", func(t *testing.T) {
		assignmentsInMonth := []Assignment{
			{EmployeeID: "a", ShiftCode: "C11", Date: day("2026-11-01")},
			{EmployeeID: "b", ShiftCode: "C22", Date: day("2026-11-01")},
			{EmployeeID: "c", ShiftCode: "C33", Date: day("2026-11-01")},
		}
		if codes := testerCodes(ValidateMonth(ValidateInput{Assignments: assignmentsInMonth})); codes["SHIFT_ORDER"] {
			t.Fatal("ValidateMonth unexpectedly evaluated an assignment from October")
		}
	})
}

type testerReplacementRepo struct {
	assignment Assignment
	setCalls   int
}

func (r *testerReplacementRepo) Month(context.Context, int, int) ([]Assignment, []OffDay, []ShiftType, error) {
	return []Assignment{r.assignment}, nil, nil, nil
}
func (r *testerReplacementRepo) SetAssignment(_ context.Context, a Assignment) error {
	r.assignment = a
	r.setCalls++
	return nil
}
func (*testerReplacementRepo) ClearAssignment(context.Context, time.Time, string) error { return nil }
func (*testerReplacementRepo) AddOffDay(context.Context, OffDay) error                  { return nil }
func (*testerReplacementRepo) RemoveOffDay(context.Context, time.Time, string) error    { return nil }

func TestTesterSetAssignmentEdgeCases(t *testing.T) {
	d := day("2026-10-01")
	for _, status := range []string{"published", "locked"} {
		err := NewService(&testRepo{}, testStaff{employee: Employee{ID: "e"}}, testCal{status: status, workday: true}).SetAssignment(context.Background(), d, "e", "C11")
		if !errors.Is(err, ErrMonthNotEditable) {
			t.Errorf("%s month: got %v, want ErrMonthNotEditable", status, err)
		}
	}
	if err := NewService(&testRepo{}, testStaff{err: ErrNotFound}, testCal{status: "draft", workday: true}).SetAssignment(context.Background(), d, "e", "C11"); !errors.Is(err, ErrEmployeeInactive) {
		t.Errorf("inactive employee: got %v, want ErrEmployeeInactive", err)
	}
	if err := NewService(&testRepo{offs: []OffDay{{EmployeeID: "e", Date: d}}}, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: true}).SetAssignment(context.Background(), d, "e", "HC"); !errors.Is(err, ErrOffDay) {
		t.Errorf("personal day: got %v, want ErrOffDay", err)
	}
	if err := NewService(&testRepo{assignments: []Assignment{{EmployeeID: "x", ShiftCode: "C11", Date: d}}}, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: true}).SetAssignment(context.Background(), d, "e", "C11"); !errors.Is(err, ErrSlotTaken) {
		t.Errorf("occupied slot: got %v, want ErrSlotTaken", err)
	}
	if err := NewService(&testRepo{}, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: false}).SetAssignment(context.Background(), d, "e", "HC"); !errors.Is(err, ErrShiftNotAllowed) {
		t.Errorf("HC on non-workday: got %v, want ErrShiftNotAllowed", err)
	}

	repo := &testerReplacementRepo{assignment: Assignment{EmployeeID: "e", ShiftCode: "C11", Date: d}}
	err := NewService(repo, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: true}).SetAssignment(context.Background(), d, "e", "C22")
	if err != nil || repo.setCalls != 1 || repo.assignment.ShiftCode != "C22" {
		t.Fatalf("same employee replacement: err=%v setCalls=%d assignment=%+v", err, repo.setCalls, repo.assignment)
	}
}
