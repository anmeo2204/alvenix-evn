package wiring

import (
	"context"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/modules/staff"
	"time"
)

type rosterStaffAdapter struct{ s *staff.Service }

func NewRosterStaffAdapter(s *staff.Service) roster.StaffDirectory { return rosterStaffAdapter{s} }

func (a rosterStaffAdapter) ActiveOn(ctx context.Context, _ time.Time) ([]roster.Employee, error) {
	items, e := a.s.ListActive(ctx)
	out := make([]roster.Employee, 0, len(items))
	for _, x := range items {
		out = append(out, roster.Employee{ID: x.ID, ShortName: x.ShortName})
	}
	return out, e
}
func (a rosterStaffAdapter) ByID(ctx context.Context, id string, _ time.Time) (roster.Employee, error) {
	x, e := a.s.Get(ctx, id)
	if e != nil {
		return roster.Employee{}, e
	}
	if !x.Active {
		return roster.Employee{}, roster.ErrNotFound
	}
	return roster.Employee{ID: x.ID, ShortName: x.ShortName}, nil
}

type rosterCalendarAdapter struct{ s *calendar.Service }

func NewRosterCalendarAdapter(s *calendar.Service) roster.CalendarProvider {
	return rosterCalendarAdapter{s}
}

func (a rosterCalendarAdapter) MonthStatus(ctx context.Context, y, m int) (string, error) {
	v, e := a.s.MonthStatus(ctx, y, m)
	return string(v), e
}
func (a rosterCalendarAdapter) IsWorkday(ctx context.Context, d time.Time) (bool, error) {
	return a.s.IsWorkday(ctx, d)
}
func (a rosterCalendarAdapter) NormDays(ctx context.Context, y, m int) (int, error) {
	// The stored month norm (editable, recomputed from holidays) is the source of truth, not a live count.
	x, e := a.s.Get(ctx, y, m)
	return x.NormDays, e
}
