package rosterreport

import (
	"testing"
	"time"
)

func TestTesterCalculationEdges(t *testing.T) {
	people := []Employee{{ID: "known", ShortName: "NV08", FullName: "Nhân viên 08"}, {ID: "idle", ShortName: "Rỗng", FullName: "Không có ca"}}
	stats := CalculateMonth(MonthData{
		Employees: people,
		Assignments: []Assignment{
			{EmployeeID: "known", ShiftCode: "C11", Date: time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)}, // Saturday
			{EmployeeID: "known", ShiftCode: "C22", Date: time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)},
			{EmployeeID: "known", ShiftCode: "C33", Date: time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)},
			{EmployeeID: "known", ShiftCode: "HC", Date: time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)},
			{EmployeeID: "unknown", ShiftCode: "C33", Date: time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)},
		},
		OffDays:    []OffDay{{EmployeeID: "known", Kind: "comp"}, {EmployeeID: "known", Kind: "other"}, {EmployeeID: "unknown", Kind: "comp"}},
		ShiftTypes: []ShiftType{{Code: "C11", CompHours: .75}, {Code: "C22", CompHours: .5}, {Code: "C33", CompHours: .5}},
		NormDays:   2,
	})
	if len(stats) != 2 {
		t.Fatalf("stats rows=%d, want 2", len(stats))
	}
	got := stats[0]
	if got.C11 != 1 || got.C22 != 1 || got.C33 != 1 || got.NightShifts != 1 || got.WeekendShifts != 1 || got.HCDays != 1 || got.CompDays != 1 || got.CompHours != 1.75 || got.TotalWork != 5 || got.Diff != 3 {
		t.Errorf("known employee stats=%+v", got)
	}
	if got := stats[1]; got.TotalWork != 0 || got.CompHours != 0 || got.WeekendShifts != 0 {
		t.Errorf("employee without assignments stats=%+v", got)
	}
}
