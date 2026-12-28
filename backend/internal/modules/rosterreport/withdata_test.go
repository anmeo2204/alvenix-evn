package rosterreport

import "testing"

func TestWithDataKeepsOnlyPeopleOfThePeriod(t *testing.T) {
	all := []DirectoryEmployee{
		{Employee: Employee{ID: "worked"}},
		{Employee: Employee{ID: "left-but-worked"}},
		{Employee: Employee{ID: "new-hire"}},
		{Employee: Employee{ID: "only-off"}},
	}
	got := withData(all, []Assignment{{EmployeeID: "worked"}, {EmployeeID: "left-but-worked"}}, []OffDay{{EmployeeID: "only-off"}})
	if len(got) != 3 || got[0].ID != "worked" || got[1].ID != "left-but-worked" || got[2].ID != "only-off" {
		t.Fatalf("got %+v", got)
	}
}
