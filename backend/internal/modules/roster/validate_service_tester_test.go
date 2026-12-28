package roster

import (
	"context"
	"testing"
	"time"
)

type testerListerRepo struct {
	assignments []Assignment
	prev        []Assignment
	from, to    time.Time
	calls       int
}

func (r *testerListerRepo) Month(context.Context, int, int) ([]Assignment, []OffDay, []ShiftType, error) {
	return r.assignments, nil, nil, nil
}
func (*testerListerRepo) SetAssignment(context.Context, Assignment) error { return nil }
func (*testerListerRepo) ClearAssignment(context.Context, time.Time, string) error {
	return nil
}
func (*testerListerRepo) AddOffDay(context.Context, OffDay) error { return nil }
func (*testerListerRepo) RemoveOffDay(context.Context, time.Time, string) error {
	return nil
}
func (r *testerListerRepo) ListAssignments(_ context.Context, from, to time.Time) ([]Assignment, error) {
	r.calls++
	r.from, r.to = from, to
	return r.prev, nil
}

func TestTesterServiceValidateLoadsOnlyThreeDayPrevTail(t *testing.T) {
	prev := []Assignment{
		{EmployeeID: "e", ShiftCode: "C11", Date: day("2026-12-29")},
		{EmployeeID: "e", ShiftCode: "C22", Date: day("2026-12-30")},
		{EmployeeID: "e", ShiftCode: "C33", Date: day("2026-12-31")},
	}
	assignments := []Assignment{{EmployeeID: "e", ShiftCode: "C11", Date: day("2027-01-01")}}
	for _, code := range []string{"C22", "C33"} {
		assignments = append(assignments, Assignment{EmployeeID: "january-" + code, ShiftCode: code, Date: day("2027-01-01")})
	}
	for d := 2; d <= 31; d++ {
		date := time.Date(2027, time.January, d, 0, 0, 0, 0, time.UTC)
		for _, code := range []string{"C11", "C22", "C33"} {
			assignments = append(assignments, Assignment{EmployeeID: date.Format("2006-01-02") + code, ShiftCode: code, Date: date})
		}
	}
	repo := &testerListerRepo{assignments: assignments, prev: prev}
	service := NewService(repo, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: true})
	violations, _, err := service.Validate(context.Background(), 2027, 1)
	if err != nil {
		t.Fatal(err)
	}
	if repo.calls != 1 || !repo.from.Equal(day("2026-12-29")) || !repo.to.Equal(day("2026-12-31")) {
		t.Fatalf("ListAssignments calls=%d range=%s..%s", repo.calls, repo.from.Format("2006-01-02"), repo.to.Format("2006-01-02"))
	}
	codes := testerCodes(violations)
	if !codes["SHIFT_ORDER"] || !codes["TOO_MANY_CONSECUTIVE"] {
		t.Fatalf("PrevTail was not applied to Jan 1: violations=%+v", violations)
	}
	for _, v := range violations {
		if v.Code == "SLOT_MISSING" || v.Date.Before(day("2027-01-01")) {
			t.Fatalf("PrevTail generated a prior-month violation: %+v", v)
		}
	}
}

type testerNoListerRepo struct{ Repository }

func TestTesterValidateWithoutOptionalListerSilentlySkipsPrevTail(t *testing.T) {
	current := []Assignment{
		{EmployeeID: "e", ShiftCode: "C11", Date: day("2027-01-01")},
		{EmployeeID: "b", ShiftCode: "C22", Date: day("2027-01-01")},
		{EmployeeID: "c", ShiftCode: "C33", Date: day("2027-01-01")},
	}
	repo := testerNoListerRepo{Repository: &testRepo{assignments: current, prev: []Assignment{{EmployeeID: "e", ShiftCode: "C33", Date: day("2026-12-31")}}}}
	if _, ok := any(repo).(AssignmentLister); ok {
		t.Fatal("test repository unexpectedly implements AssignmentLister")
	}
	service := NewService(repo, testStaff{employee: Employee{ID: "e"}}, testCal{status: "draft", workday: true})
	violations, _, err := service.Validate(context.Background(), 2027, 1)
	if err != nil {
		t.Fatal(err)
	}
	if testerCodes(violations)["SHIFT_ORDER"] {
		t.Fatalf("non-lister repository should demonstrate skipped PrevTail: %+v", violations)
	}
}
