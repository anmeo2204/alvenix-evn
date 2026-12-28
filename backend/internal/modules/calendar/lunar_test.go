package calendar

import (
	"context"
	"testing"
	"time"
)

func TestLunarNewYearMatchesKnownDates(t *testing.T) {
	for year, want := range map[int]string{
		2020: "2020-01-25", 2023: "2023-01-22", 2024: "2024-02-10", 2025: "2025-01-29",
		2026: "2026-02-17", 2027: "2027-02-06", 2033: "2033-01-31",
	} {
		if got := dateOf(lunarToJD(1, 1, year)).Format("2006-01-02"); got != want {
			t.Errorf("Tết %d = %s, want %s", year, got, want)
		}
	}
	// Hùng Kings' day (10/3 lunar); 2023 has a leap 2nd month, so the offset path is exercised.
	for year, want := range map[int]string{2023: "2023-04-29", 2024: "2024-04-18", 2025: "2025-04-07", 2026: "2026-04-26"} {
		if got := dateOf(lunarToJD(10, 3, year)).Format("2006-01-02"); got != want {
			t.Errorf("Giỗ Tổ %d = %s, want %s", year, got, want)
		}
	}
}

func TestStatutoryHolidays2026(t *testing.T) {
	got := StatutoryHolidays(2026)
	if len(got) != 11 {
		t.Fatalf("len=%d", len(got))
	}
	eve := got[1]
	if eve.Day != time.Date(2026, 2, 16, 0, 0, 0, 0, time.UTC) || eve.LunarLabel == nil || *eve.LunarLabel != "29 tháng Chạp" {
		t.Fatalf("eve=%+v %v", eve, *eve.LunarLabel)
	}
	if got[5].Day.Format("2006-01-02") != "2026-02-20" || *got[5].LunarLabel != "Mùng 4 Tết" {
		t.Fatalf("mùng 4=%+v", got[5])
	}
}

func TestSuggestHolidaysCopiesOwnDaysAndMarksExisting(t *testing.T) {
	r := &memoryRepo{months: map[[2]int]Month{}, holidays: []Holiday{
		{ID: "a", Day: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), Label: "Ngày truyền thống ngành", Kind: "off"},
		{ID: "b", Day: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Label: "Tết Dương lịch", Kind: "off"},
		{ID: "c", Day: time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), Label: "Quốc tế Lao động", Kind: "off"},
	}}
	got, err := NewService(r).SuggestHolidays(context.Background(), 2027)
	if err != nil || len(got) != 12 {
		t.Fatalf("len=%d err=%v", len(got), err)
	}
	last := got[len(got)-1]
	if last.Label != "Ngày truyền thống ngành" || last.Day.Format("2006-01-02") != "2027-11-24" || last.Exists {
		t.Fatalf("copied=%+v", last)
	}
	for _, x := range got {
		if x.Exists != (x.Day.Format("2006-01-02") == "2027-05-01") {
			t.Fatalf("exists flag wrong for %+v", x)
		}
	}
	if _, err := NewService(r).SuggestHolidays(context.Background(), 1500); err == nil {
		t.Fatal("expected range validation")
	}
}
