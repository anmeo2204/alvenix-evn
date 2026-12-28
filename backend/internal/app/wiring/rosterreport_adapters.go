package wiring

import (
	"context"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/modules/staff"
	"time"
)

type rosterReportReader struct{ s *roster.Service }

func NewRosterReportReader(s *roster.Service) rosterreport.RosterReader { return rosterReportReader{s} }

func (a rosterReportReader) GetMonth(c context.Context, y, m int) ([]rosterreport.Assignment, []rosterreport.OffDay, []rosterreport.ShiftType, error) {
	as, os, ss, e := a.s.GetMonth(c, y, m)
	ra := make([]rosterreport.Assignment, len(as))
	for i, x := range as {
		ra[i] = rosterreport.Assignment{EmployeeID: x.EmployeeID, ShiftCode: x.ShiftCode, Date: x.Date}
	}
	ro := make([]rosterreport.OffDay, len(os))
	for i, x := range os {
		ro[i] = rosterreport.OffDay{EmployeeID: x.EmployeeID, Kind: x.Kind, Date: x.Date}
	}
	rs := make([]rosterreport.ShiftType, len(ss))
	for i, x := range ss {
		rs[i] = rosterreport.ShiftType{Code: x.Code, CompHours: x.CompHours}
	}
	return ra, ro, rs, e
}

type rosterReportStaff struct{ s *staff.Service }

func NewRosterReportStaff(s *staff.Service) rosterreport.StaffDirectory { return rosterReportStaff{s} }

func (a rosterReportStaff) All(c context.Context) ([]rosterreport.DirectoryEmployee, error) {
	xs, e := a.s.All(c)
	out := make([]rosterreport.DirectoryEmployee, len(xs))
	for i, x := range xs {
		out[i] = rosterreport.DirectoryEmployee{Employee: rosterreport.Employee{ID: x.ID, ShortName: x.ShortName, FullName: x.FullName}, HRCode: x.HRCode}
	}
	return out, e
}

type rosterReportCalendar struct{ s *calendar.Service }

func NewRosterReportCalendar(s *calendar.Service) rosterreport.CalendarProvider {
	return rosterReportCalendar{s}
}

func (a rosterReportCalendar) NormDays(c context.Context, y, m int) (int, error) {
	// The stored month norm (editable, recomputed from holidays) is the source of truth, not a live count.
	x, e := a.s.Get(c, y, m)
	return x.NormDays, e
}
func (a rosterReportCalendar) MonthStatus(c context.Context, y, m int) (string, error) {
	v, e := a.s.MonthStatus(c, y, m)
	return string(v), e
}
func (a rosterReportCalendar) IsWorkday(c context.Context, d time.Time) (bool, error) {
	return a.s.IsWorkday(c, d)
}
