// Package rosterreport calculates read-only roster statistics.
package rosterreport

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidPeriod = errors.New("invalid report period")

type Assignment struct {
	EmployeeID, ShiftCode string
	Date                  time.Time
}
type OffDay struct {
	EmployeeID, Kind string
	Date             time.Time
}
type ShiftType struct {
	Code      string
	CompHours float64
}
type Employee struct{ ID, ShortName, FullName string }
type DirectoryEmployee struct {
	Employee
	HRCode string
}
type RosterReader interface {
	GetMonth(context.Context, int, int) ([]Assignment, []OffDay, []ShiftType, error)
}
type StaffDirectory interface {
	// All returns every employee, active or not; reports keep only those with data in the period.
	All(context.Context) ([]DirectoryEmployee, error)
}
type CalendarProvider interface {
	NormDays(context.Context, int, int) (int, error)
	MonthStatus(context.Context, int, int) (string, error)
	IsWorkday(context.Context, time.Time) (bool, error)
}

type Service struct {
	roster   RosterReader
	staff    StaffDirectory
	calendar CalendarProvider
}

func NewService(r RosterReader, s StaffDirectory, c CalendarProvider) *Service {
	return &Service{r, s, c}
}
func (s *Service) MonthStats(ctx context.Context, year, month int) ([]EmployeeStats, error) {
	if month < 1 || month > 12 {
		return nil, ErrInvalidPeriod
	}
	all, err := s.staff.All(ctx)
	if err != nil {
		return nil, err
	}
	a, o, sh, err := s.roster.GetMonth(ctx, year, month)
	if err != nil {
		return nil, err
	}
	emps := withData(all, a, o)
	n, err := s.calendar.NormDays(ctx, year, month)
	if err != nil {
		return nil, err
	}
	people := make([]Employee, len(emps))
	for i, e := range emps {
		people[i] = e.Employee
	}
	return CalculateMonth(MonthData{Employees: people, Assignments: a, OffDays: o, ShiftTypes: sh, NormDays: n}), nil
}

func (s *Service) MonthData(ctx context.Context, year, month int) (MonthData, error) {
	if month < 1 || month > 12 {
		return MonthData{}, ErrInvalidPeriod
	}
	all, e := s.staff.All(ctx)
	if e != nil {
		return MonthData{}, e
	}
	a, o, sh, e := s.roster.GetMonth(ctx, year, month)
	if e != nil {
		return MonthData{}, e
	}
	emps := withData(all, a, o)
	n, e := s.calendar.NormDays(ctx, year, month)
	if e != nil {
		return MonthData{}, e
	}
	d := MonthData{Assignments: a, OffDays: o, ShiftTypes: sh, NormDays: n, HRCodes: map[string]string{}, CompanyOff: map[string]bool{}}
	for _, x := range emps {
		d.Employees = append(d.Employees, Employee{ID: x.ID, ShortName: x.ShortName, FullName: x.FullName})
		d.HRCodes[x.ID] = x.HRCode
	}
	for day := 1; day <= time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day(); day++ {
		date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		work, err := s.calendar.IsWorkday(ctx, date)
		if err != nil {
			return MonthData{}, err
		}
		if !work && date.Weekday() != time.Saturday && date.Weekday() != time.Sunday {
			d.CompanyOff[date.Format("2006-01-02")] = true
		}
	}
	return d, nil
}
func (s *Service) YearSummary(ctx context.Context, year int) (YearSummary, error) {
	if year < 1 || year > 9999 {
		return YearSummary{}, ErrInvalidPeriod
	}
	var d YearSummaryData
	seen := map[string]bool{}
	for m := 1; m <= 12; m++ {
		rows, e := s.MonthStats(ctx, year, m)
		if e != nil {
			return YearSummary{}, e
		}
		d.Months[m-1] = rows
		// The year lists everyone who worked in it, including people who left later.
		for _, r := range rows {
			if !seen[r.EmployeeID] {
				seen[r.EmployeeID] = true
				d.Employees = append(d.Employees, Employee{ID: r.EmployeeID, ShortName: r.ShortName, FullName: r.FullName})
			}
		}
	}
	return CalculateYear(d), nil
}

// withData keeps the employees who have an assignment or a day off in the period, so a month's report
// shows the people who worked it: new hires do not appear in old months and leavers stay in them.
func withData(all []DirectoryEmployee, a []Assignment, o []OffDay) []DirectoryEmployee {
	has := map[string]bool{}
	for _, x := range a {
		has[x.EmployeeID] = true
	}
	for _, x := range o {
		has[x.EmployeeID] = true
	}
	var out []DirectoryEmployee
	for _, e := range all {
		if has[e.ID] {
			out = append(out, e)
		}
	}
	return out
}

type EmployeeStats struct {
	EmployeeID    string  `json:"employee_id"`
	ShortName     string  `json:"short_name"`
	FullName      string  `json:"full_name"`
	C11           int     `json:"c11"`
	C22           int     `json:"c22"`
	C33           int     `json:"c33"`
	Shifts        int     `json:"shifts"`
	WeekendShifts int     `json:"weekend_shifts"`
	NightShifts   int     `json:"night_shifts"`
	HCDays        int     `json:"hc_days"`
	CompDays      int     `json:"comp_days"`
	CompHours     float64 `json:"comp_hours"`
	TotalWork     int     `json:"total_work"`
	NormDays      int     `json:"norm_days"`
	Diff          int     `json:"diff"`
}
type MonthData struct {
	Employees   []Employee
	HRCodes     map[string]string
	CompanyOff  map[string]bool
	Assignments []Assignment
	OffDays     []OffDay
	ShiftTypes  []ShiftType
	NormDays    int
}
type YearEmployee struct {
	EmployeeID    string `json:"employee_id"`
	ShortName     string `json:"short_name"`
	FullName      string `json:"full_name"`
	C11           int    `json:"c11"`
	C22           int    `json:"c22"`
	C33           int    `json:"c33"`
	WeekendShifts int    `json:"weekend_shifts"`
	Shifts        int    `json:"shifts"`
}
type YearSummaryData struct {
	Employees []Employee
	Months    [12][]EmployeeStats
}
type YearSummary struct {
	Employees []YearEmployee `json:"employees"`
	Months    []YearEmployee `json:"months"`
	Total     YearEmployee   `json:"total"`
}

func CalculateYear(d YearSummaryData) YearSummary {
	r := YearSummary{Months: make([]YearEmployee, 12)}
	byID := map[string]int{}
	for _, e := range d.Employees {
		byID[e.ID] = len(r.Employees)
		r.Employees = append(r.Employees, YearEmployee{EmployeeID: e.ID, ShortName: e.ShortName, FullName: e.FullName})
	}
	for m, rows := range d.Months {
		for _, s := range rows {
			i, ok := byID[s.EmployeeID]
			if !ok {
				continue
			}
			x := &r.Employees[i]
			x.C11 += s.C11
			x.C22 += s.C22
			x.C33 += s.C33
			x.WeekendShifts += s.WeekendShifts
			x.Shifts += s.Shifts
			y := &r.Months[m]
			y.C11 += s.C11
			y.C22 += s.C22
			y.C33 += s.C33
			y.WeekendShifts += s.WeekendShifts
			y.Shifts += s.Shifts
		}
	}
	for _, x := range r.Employees {
		r.Total.C11 += x.C11
		r.Total.C22 += x.C22
		r.Total.C33 += x.C33
		r.Total.WeekendShifts += x.WeekendShifts
		r.Total.Shifts += x.Shifts
	}
	return r
}

func CalculateMonth(d MonthData) []EmployeeStats {
	out := make([]EmployeeStats, len(d.Employees))
	byID := make(map[string]int, len(out))
	coeff := map[string]float64{}
	for i, e := range d.Employees {
		out[i] = EmployeeStats{EmployeeID: e.ID, ShortName: e.ShortName, FullName: e.FullName, NormDays: d.NormDays}
		byID[e.ID] = i
	}
	for _, s := range d.ShiftTypes {
		coeff[s.Code] = s.CompHours
	}
	for _, a := range d.Assignments {
		i, ok := byID[a.EmployeeID]
		if !ok {
			continue
		}
		x := &out[i]
		switch a.ShiftCode {
		case "C11":
			x.C11++
		case "C22":
			x.C22++
		case "C33":
			x.C33++
		}
		if a.ShiftCode == "C11" || a.ShiftCode == "C22" || a.ShiftCode == "C33" {
			x.Shifts++
			if a.Date.Weekday() == time.Saturday || a.Date.Weekday() == time.Sunday {
				x.WeekendShifts++
			}
		} else if a.ShiftCode == "HC" {
			x.HCDays++
		}
	}
	for _, o := range d.OffDays {
		if i, ok := byID[o.EmployeeID]; ok && o.Kind == "comp" {
			out[i].CompDays++
		}
	}
	for i := range out {
		x := &out[i]
		x.NightShifts = x.C33
		x.CompHours = float64(x.C11)*coeff["C11"] + float64(x.C22)*coeff["C22"] + float64(x.C33)*coeff["C33"]
		x.TotalWork = x.HCDays + x.Shifts + x.CompDays
		x.Diff = x.TotalWork - x.NormDays
	}
	return out
}
