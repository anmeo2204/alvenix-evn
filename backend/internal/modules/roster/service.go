package roster

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Service struct {
	repo  Repository
	staff StaffDirectory
	cal   CalendarProvider
}

func NewService(repo Repository, staff StaffDirectory, cal CalendarProvider) *Service {
	return &Service{repo: repo, staff: staff, cal: cal}
}
func (s *Service) GetMonth(ctx context.Context, y, m int) ([]Assignment, []OffDay, []ShiftType, error) {
	return s.repo.Month(ctx, y, m)
}
func (s *Service) MonthStatus(ctx context.Context, y, m int) (string, error) {
	return s.cal.MonthStatus(ctx, y, m)
}
func (s *Service) NormDays(ctx context.Context, y, m int) (int, error) {
	return s.cal.NormDays(ctx, y, m)
}
func (s *Service) editable(ctx context.Context, d time.Time) error {
	st, e := s.cal.MonthStatus(ctx, d.Year(), int(d.Month()))
	if e != nil {
		return e
	}
	if st != "draft" {
		return ErrMonthNotEditable
	}
	return nil
}
func (s *Service) SetAssignment(ctx context.Context, d time.Time, id, code string) error {
	if e := s.editable(ctx, d); e != nil {
		return e
	}
	_, e := s.staff.ByID(ctx, id, d)
	if e != nil {
		if errors.Is(e, ErrNotFound) {
			return ErrEmployeeInactive
		}
		return e
	}
	_, offs, _, e := s.repo.Month(ctx, d.Year(), int(d.Month()))
	if e != nil {
		return e
	}
	for _, o := range offs {
		if o.EmployeeID == id && sameDay(o.Date, d) {
			return ErrOffDay
		}
	}
	if code == "HC" {
		workday, e := s.cal.IsWorkday(ctx, d)
		if e != nil {
			return e
		}
		if !workday {
			return ErrHCNotWorkday
		}
	}
	assignments, _, _, e := s.repo.Month(ctx, d.Year(), int(d.Month()))
	if e != nil {
		return e
	}
	if code != "HC" {
		for _, a := range assignments {
			if sameDay(a.Date, d) && a.ShiftCode == code && a.EmployeeID != id {
				return ErrSlotTaken
			}
		}
	}
	return s.repo.SetAssignment(ctx, Assignment{EmployeeID: id, ShiftCode: code, Date: d})
}
func (s *Service) ClearAssignment(ctx context.Context, d time.Time, id string) error {
	if e := s.editable(ctx, d); e != nil {
		return e
	}
	return s.repo.ClearAssignment(ctx, d, id)
}
func (s *Service) AddOffDay(ctx context.Context, o OffDay) error {
	if e := s.editable(ctx, o.Date); e != nil {
		return e
	}
	return s.repo.AddOffDay(ctx, o)
}
func (s *Service) RemoveOffDay(ctx context.Context, d time.Time, id string) error {
	if e := s.editable(ctx, d); e != nil {
		return e
	}
	return s.repo.RemoveOffDay(ctx, d, id)
}
func (s *Service) RequestSwap(ctx context.Context, assignmentID, toEmployeeID, reason, requestedBy string) (Swap, error) {
	r, ok := s.repo.(SwapRepository)
	if !ok {
		return Swap{}, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Swap{}, ErrShiftNotAllowed
	}
	a, e := r.AssignmentByID(ctx, assignmentID)
	if e != nil {
		return Swap{}, e
	}
	status, e := s.cal.MonthStatus(ctx, a.Date.Year(), int(a.Date.Month()))
	if e != nil {
		return Swap{}, e
	}
	if status != "published" {
		return Swap{}, ErrMonthNotEditable
	}
	if a.EmployeeID == toEmployeeID {
		return Swap{}, ErrShiftNotAllowed
	}
	_, lookupErr := s.staff.ByID(ctx, toEmployeeID, a.Date)
	if lookupErr != nil {
		if errors.Is(lookupErr, ErrNotFound) {
			return Swap{}, ErrEmployeeInactive
		}
		return Swap{}, lookupErr
	}
	pending, e := r.HasPendingSwap(ctx, assignmentID)
	if e != nil {
		return Swap{}, e
	}
	if pending {
		return Swap{}, ErrSwapPendingExists
	}
	return r.CreateSwap(ctx, Swap{AssignmentID: assignmentID, FromEmployeeID: a.EmployeeID, WorkDate: a.Date, ShiftCode: a.ShiftCode, ToEmployeeID: toEmployeeID, Reason: reason, Status: "pending", RequestedBy: requestedBy})
}
func (s *Service) Approve(ctx context.Context, id, approver string) error {
	r, ok := s.repo.(SwapRepository)
	if !ok {
		return ErrNotFound
	}
	sw, e := r.SwapByID(ctx, id)
	if e != nil {
		return e
	}
	if sw.Status != "pending" {
		return ErrSwapNotPending
	}
	if sw.RequestedBy == approver {
		return ErrSwapSelfApprove
	}
	a, e := r.AssignmentByID(ctx, sw.AssignmentID)
	if e != nil {
		return e
	}
	if a.EmployeeID != sw.FromEmployeeID || !sameDay(a.Date, sw.WorkDate) || a.ShiftCode != sw.ShiftCode {
		return ErrSwapStale
	}
	status, e := s.cal.MonthStatus(ctx, a.Date.Year(), int(a.Date.Month()))
	if e != nil {
		return e
	}
	if status != "published" {
		return ErrMonthNotEditable
	}
	recipients, e := s.staff.ActiveOn(ctx, a.Date)
	if e != nil {
		return e
	}
	active := false
	for _, employee := range recipients {
		if employee.ID == sw.ToEmployeeID {
			active = true
			break
		}
	}
	if !active {
		return ErrEmployeeInactive
	}
	current, offs, _, e := s.repo.Month(ctx, a.Date.Year(), int(a.Date.Month()))
	if e != nil {
		return e
	}
	emps, e := s.staff.ActiveOn(ctx, a.Date)
	if e != nil {
		return e
	}
	byID := map[string]Employee{}
	for _, x := range emps {
		byID[x.ID] = x
	}
	work := map[string]bool{}
	for d := time.Date(a.Date.Year(), a.Date.Month(), 1, 0, 0, 0, 0, time.UTC); d.Month() == a.Date.Month(); d = d.AddDate(0, 0, 1) {
		work[d.Format("2006-01-02")], e = s.cal.IsWorkday(ctx, d)
		if e != nil {
			return e
		}
	}
	monthStart := time.Date(a.Date.Year(), a.Date.Month(), 1, 0, 0, 0, 0, time.UTC)
	prevEnd := monthStart.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -2)
	var tail []Assignment
	if l, ok := s.repo.(AssignmentLister); ok {
		tail, e = l.ListAssignments(ctx, prevStart, prevEnd)
		if e != nil {
			return e
		}
	}
	before := ValidateMonth(ValidateInput{Year: a.Date.Year(), Month: int(a.Date.Month()), PrevTail: tail, Assignments: current, OffDays: offs, Employees: byID, Workdays: work})
	next := append([]Assignment(nil), current...)
	target := -1
	for i := range next {
		if next[i].ID == a.ID {
			next[i].EmployeeID = sw.ToEmployeeID
		}
		if next[i].Date.Format("2006-01-02") == a.Date.Format("2006-01-02") && next[i].EmployeeID == sw.ToEmployeeID && next[i].ID != a.ID {
			target = i
		}
	}
	if target >= 0 {
		next[target].EmployeeID = a.EmployeeID
	}
	after := ValidateMonth(ValidateInput{Year: a.Date.Year(), Month: int(a.Date.Month()), PrevTail: tail, Assignments: next, OffDays: offs, Employees: byID, Workdays: work})
	if added := newViolations(before, after); len(added) > 0 {
		return &SwapViolationError{Violations: added}
	}
	status, e = s.cal.MonthStatus(ctx, a.Date.Year(), int(a.Date.Month()))
	if e != nil {
		return e
	}
	if status != "published" {
		return ErrMonthNotEditable
	}
	return r.ApplySwap(ctx, id, approver)
}
func newViolations(before, after []Violation) []Violation {
	var added []Violation
	old := map[string]bool{}
	for _, v := range before {
		old[v.Code+v.Date.Format("2006-01-02")+v.EmployeeID] = true
	}
	for _, v := range after {
		if !old[v.Code+v.Date.Format("2006-01-02")+v.EmployeeID] {
			added = append(added, v)
		}
	}
	return added
}
func (s *Service) Reject(ctx context.Context, id, approver string) error {
	r, ok := s.repo.(SwapRepository)
	if !ok {
		return ErrNotFound
	}
	sw, e := r.SwapByID(ctx, id)
	if e != nil {
		return e
	}
	if sw.Status != "pending" {
		return ErrSwapNotPending
	}
	if sw.RequestedBy == approver {
		return ErrSwapSelfApprove
	}
	return r.DecideSwap(ctx, id, approver, "rejected")
}
func (s *Service) Cancel(ctx context.Context, id, requester string) error {
	r, ok := s.repo.(SwapRepository)
	if !ok {
		return ErrNotFound
	}
	sw, e := r.SwapByID(ctx, id)
	if e != nil {
		return e
	}
	if sw.RequestedBy != requester {
		return ErrSwapRequester
	}
	if sw.Status != "pending" {
		return ErrSwapNotPending
	}
	return r.DecideSwap(ctx, id, requester, "cancelled")
}
func (s *Service) List(ctx context.Context, y, m int, status string) ([]Swap, error) {
	r, ok := s.repo.(SwapRepository)
	if !ok {
		return nil, ErrNotFound
	}
	return r.ListSwaps(ctx, y, m, status)
}
func (s *Service) Validate(ctx context.Context, y, m int) ([]Violation, []Violation, error) {
	a, o, _, e := s.repo.Month(ctx, y, m)
	if e != nil {
		return nil, nil, e
	}
	employees, e := s.staff.ActiveOn(ctx, time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC))
	if e != nil {
		return nil, nil, e
	}
	status, e := s.cal.MonthStatus(ctx, y, m)
	if e != nil {
		return nil, nil, e
	}
	// Old data keeps its own people: only a draft of the current or a future month expects every active
	// employee (so a new hire with no days is flagged short). Elsewhere only people with data count.
	now := time.Now()
	expectAll := status == "draft" && (y > now.Year() || (y == now.Year() && m >= int(now.Month())))
	has := map[string]bool{}
	for _, x := range a {
		has[x.EmployeeID] = true
	}
	for _, x := range o {
		has[x.EmployeeID] = true
	}
	expectAll = expectAll || len(has) == 0 // an empty month expects every active employee
	byID := make(map[string]Employee, len(employees))
	for _, employee := range employees {
		if expectAll || has[employee.ID] {
			byID[employee.ID] = employee
		}
	}
	workdays := make(map[string]bool)
	for d := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC); d.Month() == time.Month(m); d = d.AddDate(0, 0, 1) {
		workdays[d.Format("2006-01-02")], e = s.cal.IsWorkday(ctx, d)
		if e != nil {
			return nil, nil, e
		}
	}
	norm, e := s.cal.NormDays(ctx, y, m)
	if e != nil {
		return nil, nil, e
	}
	monthStart := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	prevEnd := monthStart.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -2)
	var prev []Assignment
	if lister, ok := s.repo.(AssignmentLister); ok {
		prev, e = lister.ListAssignments(ctx, prevStart, prevEnd)
		if e != nil {
			return nil, nil, e
		}
	}
	input := ValidateInput{Year: y, Month: m, NormDays: norm, Assignments: a, PrevTail: prev, OffDays: o, Employees: byID, Workdays: workdays}
	return ValidateMonth(input), ValidateWarnings(input), nil
}
func sameDay(a, b time.Time) bool { return a.Format("2006-01-02") == b.Format("2006-01-02") }
