package calendar

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testerRepo struct {
	*memoryRepo
	creates int
}

func (r *testerRepo) CreateMonth(c context.Context, m Month) (Month, error) {
	r.creates++
	return r.memoryRepo.CreateMonth(c, m)
}

func TestTesterCalendarInputAndRepeatedCalls(t *testing.T) {
	ctx := context.Background()
	r := &testerRepo{memoryRepo: &memoryRepo{months: map[[2]int]Month{}}}
	s := NewService(r)

	for _, month := range []int{0, 13, -1} {
		if _, err := s.GetOrCreate(ctx, 2026, month); err == nil {
			t.Errorf("GetOrCreate month %d accepted", month)
		}
	}
	for _, year := range []int{0, -1} {
		if _, err := s.GetOrCreate(ctx, year, 1); err == nil {
			t.Errorf("GetOrCreate year %d accepted", year)
		}
	}

	first, err := s.GetOrCreate(ctx, 2026, 10)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.GetOrCreate(ctx, 2026, 10)
	if err != nil || first != second || r.creates != 1 {
		t.Fatalf("repeated GetOrCreate: first=%+v second=%+v creates=%d err=%v", first, second, r.creates, err)
	}
	if err := s.Publish(ctx, 2026, 10, "tester-user"); err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(ctx, 2026, 10, "tester-user"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("second publish error=%v, want invalid transition", err)
	}

	r2 := &testerRepo{memoryRepo: &memoryRepo{months: map[[2]int]Month{}}}
	if err := NewService(r2).Lock(ctx, 2026, 10, "tester-user"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("lock from draft error=%v, want invalid transition", err)
	}
	r3 := &testerRepo{memoryRepo: &memoryRepo{months: map[[2]int]Month{}}}
	s3 := NewService(r3)
	if err := s3.Publish(ctx, 2026, 10, "tester-user"); err != nil {
		t.Fatal(err)
	}
	if err := s3.Lock(ctx, 2026, 10, "tester-user"); err != nil {
		t.Fatal(err)
	}
	if err := s3.SetNormDays(ctx, 2026, 10, 20); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("set norm days on locked month error=%v, want invalid transition", err)
	}
}

func TestTesterHolidayDuplicateAndLabel(t *testing.T) {
	r := &memoryRepo{months: map[[2]int]Month{}}
	s := NewService(r)
	ctx := context.Background()
	day := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	created, err := s.CreateHoliday(ctx, Holiday{Day: day, Label: "  Nghỉ chung  ", Kind: "off"})
	if err != nil || created.Label != "Nghỉ chung" {
		t.Fatalf("create holiday=%+v err=%v", created, err)
	}
	if _, err := s.CreateHoliday(ctx, Holiday{Day: day, Label: "Ngày trùng"}); !errors.Is(err, ErrHolidayExists) {
		t.Fatalf("duplicate holiday error=%v, want ErrHolidayExists", err)
	}
	if _, err := s.CreateHoliday(ctx, Holiday{Day: day.AddDate(0, 0, 1), Label: " \t "}); err == nil {
		t.Fatal("blank label accepted")
	}
}

func TestTesterNormDaysLeapAndHolidayEdges(t *testing.T) {
	if got := NormDays(2024, 2, nil); got != 21 {
		t.Fatalf("leap February norm days=%d, want 21", got)
	}
	weekend := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if got := NormDays(2026, 11, []Holiday{{Day: weekend, Kind: "off"}}); got != 21 {
		t.Fatalf("weekend holiday norm days=%d, want 21", got)
	}
	weekday := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	if got := NormDays(2026, 11, []Holiday{{Day: weekday, Kind: "note"}}); got != 21 {
		t.Fatalf("non-company-off holiday norm days=%d, want 21", got)
	}
}

func TestTesterHolidayKindValidationAndWorkday(t *testing.T) {
	r := &memoryRepo{months: map[[2]int]Month{}}
	s := NewService(r)
	ctx := context.Background()
	sat := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	if _, err := s.CreateHoliday(ctx, Holiday{Day: sat, Label: "x", Kind: "bad"}); err == nil {
		t.Fatal("invalid kind accepted")
	}
	h, err := s.CreateHoliday(ctx, Holiday{Day: sat, Label: "Làm bù", Kind: KindMakeup})
	if err != nil || h.Kind != KindMakeup {
		t.Fatalf("h=%+v err=%v", h, err)
	}
	if ok, _ := s.IsWorkday(ctx, sat); !ok {
		t.Fatal("makeup Saturday must be a workday")
	}
	d, _ := s.CreateHoliday(ctx, Holiday{Day: sat.AddDate(0, 0, 2), Label: "Nghỉ"})
	if d.Kind != KindOff {
		t.Fatalf("default kind=%q, want off", d.Kind)
	}
}
