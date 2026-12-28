package calendar

import (
	"context"
	"errors"
	"golang-core/backend/internal/shared/apperror"
	"strings"
	"time"
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(r Repository) *Service { return &Service{repo: r, now: time.Now} }
func invalid(field, code string) error {
	return &apperror.Error{Kind: apperror.Validation, PublicMessage: "Invalid calendar input", Fields: []apperror.FieldError{{Field: field, Code: code}}}
}
func (s *Service) CreateHoliday(c context.Context, h Holiday) (Holiday, error) {
	h.Label = strings.TrimSpace(h.Label)
	if h.Label == "" {
		return Holiday{}, invalid("label", "required")
	}
	if h.Day.IsZero() {
		return Holiday{}, invalid("day", "required")
	}
	if h.Kind == "" {
		h.Kind = KindOff
	}
	if !validKind(h.Kind) {
		return Holiday{}, invalid("kind", "oneof")
	}
	return s.repo.CreateHoliday(c, h)
}
func (s *Service) UpdateHoliday(c context.Context, h Holiday) (Holiday, error) {
	h.Label = strings.TrimSpace(h.Label)
	if h.ID == "" {
		return Holiday{}, invalid("id", "required")
	}
	if h.Label == "" {
		return Holiday{}, invalid("label", "required")
	}
	if h.Day.IsZero() {
		return Holiday{}, invalid("day", "required")
	}
	if h.Kind == "" {
		h.Kind = KindOff
	}
	if !validKind(h.Kind) {
		return Holiday{}, invalid("kind", "oneof")
	}
	return s.repo.UpdateHoliday(c, h)
}
func (s *Service) DeleteHoliday(c context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return invalid("id", "required")
	}
	return s.repo.DeleteHoliday(c, id)
}
func (s *Service) ListHolidays(c context.Context, a, b time.Time) ([]Holiday, error) {
	if a.After(b) {
		return nil, invalid("date_range", "invalid")
	}
	return s.repo.ListHolidays(c, a, b)
}
func validMonth(y, m int) bool { return y > 0 && m >= 1 && m <= 12 }
func (s *Service) GetOrCreate(c context.Context, y, m int) (Month, error) {
	if !validMonth(y, m) {
		return Month{}, invalid("month", "range")
	}
	x, e := s.repo.GetMonth(c, y, m)
	if e == nil {
		return x, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return Month{}, e
	}
	hs, e := s.repo.Holidays(c, y, m)
	if e != nil {
		return Month{}, e
	}
	return s.repo.CreateMonth(c, Month{Year: y, Month: m, NormDays: NormDays(y, m, hs), Status: Draft})
}
func (s *Service) Get(c context.Context, y, m int) (Month, error) { return s.GetOrCreate(c, y, m) }
func (s *Service) SetNormDays(c context.Context, y, m, n int) error {
	if n < 0 {
		return invalid("norm_days", "min")
	}
	x, e := s.GetOrCreate(c, y, m)
	if e != nil {
		return e
	}
	if x.Status != Draft {
		return apperror.New(apperror.Conflict, "Month is not draft", ErrInvalidTransition)
	}
	x.NormDays = n
	return s.repo.SetMonth(c, x)
}
func (s *Service) Recompute(c context.Context, y, m int) error {
	x, e := s.GetOrCreate(c, y, m)
	if e != nil {
		return e
	}
	if x.Status != Draft {
		return apperror.New(apperror.Conflict, "Month is not draft", ErrInvalidTransition)
	}
	hs, e := s.repo.Holidays(c, y, m)
	if e != nil {
		return e
	}
	x.NormDays = NormDays(y, m, hs)
	return s.repo.SetMonth(c, x)
}
func (s *Service) transition(c context.Context, y, m int, u string, to MonthStatus) error {
	x, e := s.GetOrCreate(c, y, m)
	if e != nil {
		return e
	}
	if !((x.Status == Draft && to == Published) || (x.Status == Published && to == Locked) || (x.Status == Published && to == Draft)) {
		return apperror.New(apperror.Conflict, "Invalid calendar month transition", ErrInvalidTransition)
	}
	x.Status = to
	if to == Published {
		x.PublishedBy = &u
		t := s.now()
		x.PublishedAt = &t
	}
	return s.repo.Transition(c, y, m, x)
}
func (s *Service) Publish(c context.Context, y, m int, u string) error {
	return s.transition(c, y, m, u, Published)
}
func (s *Service) Lock(c context.Context, y, m int, u string) error {
	return s.transition(c, y, m, u, Locked)
}
func (s *Service) Reopen(c context.Context, y, m int) error { return s.transition(c, y, m, "", Draft) }
func (s *Service) MonthStatus(c context.Context, y, m int) (MonthStatus, error) {
	x, e := s.Get(c, y, m)
	return x.Status, e
}
func (s *Service) IsWorkday(c context.Context, d time.Time) (bool, error) {
	k, e := s.repo.DayKind(c, d)
	return Workday(d, k), e
}
func (s *Service) WorkdaysInMonth(c context.Context, y, m int) (int, error) {
	if !validMonth(y, m) {
		return 0, invalid("month", "range")
	}
	hs, e := s.repo.Holidays(c, y, m)
	if e != nil {
		return 0, e
	}
	return NormDays(y, m, hs), nil
}
