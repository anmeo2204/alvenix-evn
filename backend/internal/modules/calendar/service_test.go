package calendar

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memoryRepo struct {
	holidays []Holiday
	months   map[[2]int]Month
}

func (r *memoryRepo) CreateHoliday(_ context.Context, h Holiday) (Holiday, error) {
	for _, x := range r.holidays {
		if x.Day.Equal(h.Day) {
			return Holiday{}, ErrHolidayExists
		}
	}
	h.ID = "h"
	r.holidays = append(r.holidays, h)
	return h, nil
}
func (r *memoryRepo) UpdateHoliday(_ context.Context, h Holiday) (Holiday, error) {
	for i, x := range r.holidays {
		if x.ID == h.ID {
			r.holidays[i] = h
			return h, nil
		}
	}
	return Holiday{}, ErrNotFound
}
func (r *memoryRepo) DeleteHoliday(_ context.Context, id string) error {
	for i, x := range r.holidays {
		if x.ID == id {
			r.holidays = append(r.holidays[:i], r.holidays[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}
func (r *memoryRepo) ListHolidays(_ context.Context, a, b time.Time) ([]Holiday, error) {
	var out []Holiday
	for _, h := range r.holidays {
		if !h.Day.Before(a) && !h.Day.After(b) {
			out = append(out, h)
		}
	}
	return out, nil
}
func (r *memoryRepo) GetMonth(_ context.Context, y, m int) (Month, error) {
	x, ok := r.months[[2]int{y, m}]
	if !ok {
		return Month{}, ErrNotFound
	}
	return x, nil
}
func (r *memoryRepo) CreateMonth(_ context.Context, x Month) (Month, error) {
	r.months[[2]int{x.Year, x.Month}] = x
	return x, nil
}
func (r *memoryRepo) SetMonth(_ context.Context, x Month) error {
	r.months[[2]int{x.Year, x.Month}] = x
	return nil
}
func (r *memoryRepo) Transition(_ context.Context, y, m int, x Month) error {
	r.months[[2]int{y, m}] = x
	return nil
}
func (r *memoryRepo) DayKind(_ context.Context, d time.Time) (string, error) {
	for _, h := range r.holidays {
		if h.Day.Equal(d) {
			return h.Kind, nil
		}
	}
	return "", nil
}
func (r *memoryRepo) Holidays(_ context.Context, y, m int) ([]Holiday, error) {
	var out []Holiday
	for _, h := range r.holidays {
		if h.Day.Year() == y && int(h.Day.Month()) == m {
			out = append(out, h)
		}
	}
	return out, nil
}
func TestServiceTransitionsAndValidation(t *testing.T) {
	r := &memoryRepo{months: map[[2]int]Month{}}
	s := NewService(r)
	ctx := context.Background()
	if _, e := s.CreateHoliday(ctx, Holiday{Label: " "}); e == nil {
		t.Fatal("expected label validation")
	}
	m, e := s.GetOrCreate(ctx, 2026, 10)
	if e != nil || m.NormDays != 22 {
		t.Fatalf("month=%+v err=%v", m, e)
	}
	if e = s.Publish(ctx, 2026, 10, "user"); e != nil {
		t.Fatal(e)
	}
	if e = s.SetNormDays(ctx, 2026, 10, 20); e == nil {
		t.Fatal("published month edited")
	}
	if e = s.Reopen(ctx, 2026, 10); e != nil {
		t.Fatal(e)
	}
	if e = s.Reopen(ctx, 2026, 10); !errors.Is(e, ErrInvalidTransition) {
		t.Fatalf("reopen draft error=%v", e)
	}
	if e = s.Publish(ctx, 2026, 10, "user"); e != nil {
		t.Fatal(e)
	}
	if e = s.Lock(ctx, 2026, 10, "user"); e != nil {
		t.Fatal(e)
	}
	if e = s.Reopen(ctx, 2026, 10); !errors.Is(e, ErrInvalidTransition) {
		t.Fatalf("reopen locked error=%v", e)
	}
}
