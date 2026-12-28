package roster

import (
	"context"
	"errors"
	"testing"
	"time"
)

type replaceRepo struct {
	testRepo
	saved []Assignment
}

func (r *replaceRepo) ReplaceMonth(_ context.Context, _, _ time.Time, as []Assignment) error {
	r.saved = as
	return nil
}

type multiStaff struct{ people []Employee }

func (s multiStaff) ActiveOn(context.Context, time.Time) ([]Employee, error) { return s.people, nil }
func (s multiStaff) ByID(context.Context, string, time.Time) (Employee, error) {
	return Employee{}, nil
}

// weekdays of Oct 2026 (22 of them); 1 Oct 2026 is a Thursday.
func octWorkdays() map[string]bool {
	w := map[string]bool{}
	for d := day("2026-10-01"); d.Month() == time.October; d = d.AddDate(0, 0, 1) {
		w[d.Format("2006-01-02")] = d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
	}
	return w
}

func TestPlanHCReachesNormAndAvoidsDayAfterC33(t *testing.T) {
	shifts := []Assignment{
		{EmployeeID: "a", ShiftCode: "C11", Date: day("2026-10-05")},
		{EmployeeID: "a", ShiftCode: "C33", Date: day("2026-10-06")}, // 7 Oct (Wed) must stay free
		{EmployeeID: "a", ShiftCode: "C22", Date: day("2026-10-10")}, // Saturday
	}
	hc, short := PlanHC(2026, 10, 22, shifts, []string{"a"}, octWorkdays(), nil, nil)
	if len(short) != 0 {
		t.Fatalf("short=%v", short)
	}
	if got := len(hc) + len(shifts); got != 22 {
		t.Fatalf("work days=%d, want 22", got)
	}
	for _, a := range hc {
		if a.Date.Equal(day("2026-10-07")) {
			t.Fatal("HC placed the day after C33 although the employee has spare days")
		}
	}
}

func TestPlanHCNeverUsesDayAfterC33(t *testing.T) {
	// Shifts on every weekday except 7 Oct leave one free weekday, and it follows C33: it stays empty.
	var shifts []Assignment
	for d := day("2026-10-01"); d.Month() == time.October; d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || d.Equal(day("2026-10-07")) {
			continue
		}
		code := "C11"
		if d.Equal(day("2026-10-06")) {
			code = "C33"
		}
		shifts = append(shifts, Assignment{EmployeeID: "a", ShiftCode: code, Date: d})
	}
	hc, short := PlanHC(2026, 10, 22, shifts, []string{"a"}, octWorkdays(), nil, nil)
	if len(hc) != 0 || short["a"] != 1 {
		t.Fatalf("hc=%v short=%v, want no HC and 1 day short", hc, short)
	}
}

func TestPlanHCCountsCompDaysAndPrevMonthC33(t *testing.T) {
	prev := []Assignment{{EmployeeID: "a", ShiftCode: "C33", Date: day("2026-09-30")}}
	offs := []OffDay{{EmployeeID: "a", Kind: "comp", Date: day("2026-10-02")}}
	hc, _ := PlanHC(2026, 10, 21, nil, []string{"a"}, octWorkdays(), offs, prev)
	if len(hc) != 20 {
		t.Fatalf("hc=%d, want 20 (norm 21 minus one comp day)", len(hc))
	}
	for _, a := range hc {
		if a.Date.Equal(day("2026-10-01")) || a.Date.Equal(day("2026-10-02")) {
			t.Fatalf("unexpected HC on %v", a.Date)
		}
	}
}

func TestImportScheduleReplacesMonth(t *testing.T) {
	repo := &replaceRepo{}
	staff := multiStaff{people: []Employee{{ID: "1", ShortName: "An"}, {ID: "2", ShortName: "Binh"}}}
	s := NewService(repo, staff, testCal{status: "draft", workday: true})
	res, err := s.ImportSchedule(context.Background(), 2026, 10, []DayShifts{{Day: 1, C11: "an", C22: "Binh"}})
	if err != nil || res.Shifts != 2 || len(repo.saved) != res.Shifts+res.HC {
		t.Fatalf("res=%+v err=%v saved=%d", res, err, len(repo.saved))
	}
	// testCal reports every day as a workday, so each employee gets HC up to the norm of 22.
	if res.HC != 21+21 || len(res.Shortages) != 0 {
		t.Fatalf("hc=%d shortages=%v", res.HC, res.Shortages)
	}
}

func TestImportScheduleRejectsUnknownNamesAndLockedMonth(t *testing.T) {
	staff := multiStaff{people: []Employee{{ID: "1", ShortName: "An"}}}
	repo := &replaceRepo{}
	_, err := NewService(repo, staff, testCal{status: "draft", workday: true}).
		ImportSchedule(context.Background(), 2026, 10, []DayShifts{{Day: 1, C11: "An", C22: "Zed"}, {Day: 2, C11: "An", C22: "An"}})
	var ie *ImportError
	if !errors.As(err, &ie) || !errors.Is(err, ErrImportInvalid) || len(ie.Problems) != 2 || repo.saved != nil {
		t.Fatalf("err=%v saved=%v", err, repo.saved)
	}
	_, err = NewService(repo, staff, testCal{status: "published", workday: true}).ImportSchedule(context.Background(), 2026, 10, nil)
	if !errors.Is(err, ErrMonthNotEditable) {
		t.Fatalf("err=%v", err)
	}
}

func TestWarnsHCAfterC33(t *testing.T) {
	in := ValidateInput{Year: 2026, Month: 10, NormDays: 2, Assignments: []Assignment{
		{EmployeeID: "a", ShiftCode: "C33", Date: day("2026-10-01")},
		{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-02")},
	}}
	for _, v := range ValidateWarnings(in) {
		if v.Code == "WARN_HC_AFTER_C33" && v.Date.Equal(day("2026-10-02")) {
			return
		}
	}
	t.Fatal("missing WARN_HC_AFTER_C33")
}

func TestResetMonthClearsOnlyDraftMonths(t *testing.T) {
	repo := &replaceRepo{saved: []Assignment{{EmployeeID: "1", ShiftCode: "C11"}}}
	if err := NewService(repo, multiStaff{}, testCal{status: "draft"}).ResetMonth(context.Background(), 2026, 10); err != nil || len(repo.saved) != 0 {
		t.Fatalf("err=%v saved=%v", err, repo.saved)
	}
	if err := NewService(repo, multiStaff{}, testCal{status: "published"}).ResetMonth(context.Background(), 2026, 10); !errors.Is(err, ErrMonthNotEditable) {
		t.Fatalf("err=%v", err)
	}
}
