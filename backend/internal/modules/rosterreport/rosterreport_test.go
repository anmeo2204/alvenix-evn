package rosterreport

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readCSV(t *testing.T, name string) [][]string {
	t.Helper()
	f, e := os.Open(filepath.Join("testdata", name))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := csv.NewReader(f).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	return rows
}
func TestOctober2026Stats(t *testing.T) {
	emps := readCSV(t, "employees.csv")
	byName := map[string]Employee{}
	var people []Employee
	for _, r := range emps[1:] {
		e := Employee{ID: r[0], FullName: r[1], ShortName: r[2]}
		people = append(people, e)
		byName[e.ShortName] = e
	}
	var as []Assignment
	var off []OffDay
	for _, r := range readCSV(t, "2026-10.csv")[1:] {
		d, _ := time.Parse("2006-01-02", r[0])
		e, ok := byName[r[1]]
		if !ok {
			t.Fatalf("unknown employee %q", r[1])
		}
		if r[2] == "comp" {
			off = append(off, OffDay{EmployeeID: e.ID, Kind: "comp", Date: d})
		} else {
			as = append(as, Assignment{EmployeeID: e.ID, ShiftCode: r[2], Date: d})
		}
	}
	got := CalculateMonth(MonthData{Employees: people, Assignments: as, OffDays: off, ShiftTypes: []ShiftType{{"C11", .75}, {"C22", .5}, {"C33", .5}}, NormDays: 22})
	want := map[string][2]int{"NV01": {7, 3}, "NV03": {12, 3}, "NV07": {12, 4}, "NV08": {16, 5}, "NV10": {12, 4}, "NV12": {11, 5}, "NV13": {12, 3}, "NV14": {11, 4}}
	for _, s := range got {
		w := want[s.ShortName]
		if s.Shifts != w[0] || s.C33 != w[1] || s.TotalWork != 22 {
			t.Errorf("%s shifts/C33/TotalWork=%d/%d/%d want %d/%d/22", s.ShortName, s.Shifts, s.C33, s.TotalWork, w[0], w[1])
		}
	}
}
func TestYearTotalsFromFixtures(t *testing.T) {
	emps := readCSV(t, "employees.csv")
	var people []Employee
	for _, r := range emps[1:] {
		people = append(people, Employee{r[0], r[2], r[1]})
	}
	var data YearSummaryData
	data.Employees = people
	for month := 1; month <= 12; month++ {
		rows := readCSV(t, fmt.Sprintf("2026-%02d.csv", month))
		byName := map[string]Employee{}
		for _, e := range people {
			byName[e.ShortName] = e
		}
		var as []Assignment
		for _, r := range rows[1:] {
			d, _ := time.Parse("2006-01-02", r[0])
			if r[2] == "C11" || r[2] == "C22" || r[2] == "C33" {
				as = append(as, Assignment{EmployeeID: byName[r[1]].ID, ShiftCode: r[2], Date: d})
			}
		}
		stats := CalculateMonth(MonthData{Employees: people, Assignments: as})
		data.Months[month-1] = stats
	}
	g := CalculateYear(data)
	// NV14 includes records whose short name was normalized in the source data.
	for _, w := range []struct {
		name          string
		c11, c22, c33 int
	}{{"NV08", 63, 68, 72}, {"NV14", 40, 42, 41}} {
		found := false
		for _, e := range g.Employees {
			if e.ShortName == w.name {
				found = true
				if e.C11 != w.c11 || e.C22 != w.c22 || e.C33 != w.c33 {
					t.Errorf("%s actual %d/%d/%d total %d; requested %d/%d/%d", w.name, e.C11, e.C22, e.C33, e.Shifts, w.c11, w.c22, w.c33)
				}
			}
		}
		if !found {
			t.Errorf("missing %s", w.name)
		}
	}
}
