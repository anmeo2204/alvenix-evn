package roster

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func day(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
func TestValidateCodes(t *testing.T) {
	base := []Assignment{{EmployeeID: "a", ShiftCode: "C11", Date: day("2026-10-01")}, {EmployeeID: "b", ShiftCode: "C22", Date: day("2026-10-01")}, {EmployeeID: "c", ShiftCode: "C33", Date: day("2026-10-01")}}
	cases := []struct {
		name, code string
		in         ValidateInput
	}{
		{"slot missing", "SLOT_MISSING", ValidateInput{Assignments: base[:2]}},
		{"double", "DOUBLE_ASSIGN", ValidateInput{Assignments: append(append([]Assignment{}, base...), Assignment{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-01")})}},
		{"order", "SHIFT_ORDER", ValidateInput{Assignments: []Assignment{{EmployeeID: "a", ShiftCode: "C22", Date: day("2026-10-01")}, {EmployeeID: "a", ShiftCode: "C11", Date: day("2026-10-02")}}}},
		{"consecutive", "TOO_MANY_CONSECUTIVE", ValidateInput{Assignments: []Assignment{{EmployeeID: "a", ShiftCode: "C11", Date: day("2026-10-01")}, {EmployeeID: "a", ShiftCode: "C22", Date: day("2026-10-02")}, {EmployeeID: "a", ShiftCode: "C33", Date: day("2026-10-03")}, {EmployeeID: "a", ShiftCode: "C33", Date: day("2026-10-04")}}}},
		{"nonworkday", "HC_NOT_WORKDAY", ValidateInput{Assignments: []Assignment{{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-03")}}, Workdays: map[string]bool{}}},
		{"offday", "ASSIGN_ON_OFFDAY", ValidateInput{Assignments: []Assignment{{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-01")}}, OffDays: []OffDay{{EmployeeID: "a", Date: day("2026-10-01")}}, Workdays: map[string]bool{"2026-10-01": true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.Year, tc.in.Month = 2026, 10
			for _, v := range ValidateMonth(tc.in) {
				if v.Code == tc.code {
					return
				}
			}
			t.Fatalf("missing %s", tc.code)
		})
	}
}
func TestValidateWarnings(t *testing.T) {
	in := ValidateInput{Year: 2026, Month: 10, NormDays: 10, Employees: map[string]Employee{"a": {}, "b": {}}, Assignments: []Assignment{{EmployeeID: "a", ShiftCode: "C11"}, {EmployeeID: "a", ShiftCode: "C22"}, {EmployeeID: "a", ShiftCode: "C33"}, {EmployeeID: "a", ShiftCode: "C11"}, {EmployeeID: "a", ShiftCode: "C22"}, {EmployeeID: "b", ShiftCode: "C11"}}}
	codes := map[string]bool{}
	for _, v := range ValidateWarnings(in) {
		codes[v.Code] = true
	}
	if !codes["WARN_NORM_DAYS"] || !codes["WARN_BALANCE"] {
		t.Fatalf("warnings %v", codes)
	}
}
func TestValidateAcrossMonthBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, code  string
		tail, month []Assignment
	}{{"order", "SHIFT_ORDER", []Assignment{{EmployeeID: "e", ShiftCode: "C33", Date: day("2026-09-30")}}, []Assignment{{EmployeeID: "e", ShiftCode: "C11", Date: day("2026-10-01")}}}, {"consecutive", "TOO_MANY_CONSECUTIVE", []Assignment{{EmployeeID: "e", ShiftCode: "C11", Date: day("2026-09-29")}, {EmployeeID: "e", ShiftCode: "C22", Date: day("2026-09-30")}}, []Assignment{{EmployeeID: "e", ShiftCode: "C33", Date: day("2026-10-01")}, {EmployeeID: "e", ShiftCode: "C33", Date: day("2026-10-02")}}}} {
		t.Run(tc.name, func(t *testing.T) {
			v := ValidateMonth(ValidateInput{Year: 2026, Month: 10, PrevTail: tc.tail, Assignments: tc.month})
			for _, x := range v {
				if x.Code == tc.code {
					return
				}
			}
			t.Fatalf("missing %s: %+v", tc.code, v)
		})
	}
}
func TestFixturesHaveNoHardViolations(t *testing.T) {
	dir := "testdata"
	employees := map[string]Employee{}
	f, e := os.Open(filepath.Join(dir, "employees.csv"))
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(f).ReadAll()
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range rows[1:] {
		employees[r[2]] = Employee{ID: r[2]}
	}
	months := map[string][]Assignment{}
	for _, name := range []string{"2026-10.csv", "2026-11.csv"} {
		f, e = os.Open(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		rows, e = csv.NewReader(f).ReadAll()
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		var as []Assignment
		work := map[string]bool{}
		for _, r := range rows[1:] {
			d := day(r[0])
			as = append(as, Assignment{EmployeeID: r[1], ShiftCode: r[2], Date: d})
			work[r[0]] = d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && r[0] != "2026-11-24"
		}
		months[name] = as
		var prev []Assignment
		if name == "2026-11.csv" {
			for _, a := range months["2026-10.csv"] {
				if a.Date.Day() >= 29 {
					prev = append(prev, a)
				}
			}
		}
		violations := ValidateMonth(ValidateInput{Year: 2026, Month: int(day(name[:7] + "-01").Month()), PrevTail: prev, Assignments: as, Employees: employees, Workdays: work})
		if len(violations) > 0 {
			t.Errorf("%s violations: %+v", name, violations)
		}
	}
}

func TestWarnNormDaysIsPerEmployee(t *testing.T) {
	var as []Assignment
	for d := 1; d <= 3; d++ {
		as = append(as, Assignment{EmployeeID: "a", ShiftCode: "HC", Date: day("2026-10-0" + string(rune('0'+d)))}, Assignment{EmployeeID: "b", ShiftCode: "HC", Date: day("2026-10-0" + string(rune('0'+d)))})
	}
	in := ValidateInput{Year: 2026, Month: 10, NormDays: 3, Employees: map[string]Employee{"a": {ShortName: "An"}, "b": {ShortName: "Binh"}}, Assignments: as}
	for _, v := range ValidateWarnings(in) {
		if v.Code == "WARN_NORM_DAYS" {
			t.Fatalf("both employees have 3 days (norm 3) but got %+v", v)
		}
	}
	in.Assignments = as[:5] // b is one day short
	n := 0
	for _, v := range ValidateWarnings(in) {
		if v.Code == "WARN_NORM_DAYS" {
			n++
			if v.EmployeeID != "b" || v.Message != "Binh có 2 công, định mức 3" {
				t.Fatalf("got %+v", v)
			}
		}
	}
	if n != 1 {
		t.Fatalf("warnings=%d, want 1", n)
	}
}
