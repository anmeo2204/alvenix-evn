package calendar

import (
	"context"
	"fmt"
	"time"
)

// Suggestion is a proposed holiday; Exists is true when the year already has a holiday on that day.
type Suggestion struct {
	Day        time.Time `json:"day"`
	Label      string    `json:"label"`
	LunarLabel *string   `json:"lunar_label"`
	Kind       string    `json:"kind"`
	Exists     bool      `json:"exists"`
}

func dateOf(jd int) time.Time {
	d, m, y := jdToDate(jd)
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
}
func ptr(s string) *string { return &s }

// StatutoryHolidays computes the public holidays of a year: fixed solar dates (Labour Code 2019, art. 112)
// plus Tết and Hùng Kings' day from the lunar calendar. The government's yearly announcement (exact Tết span,
// the day next to 2/9, swapped working days) still has to be applied by hand.
func StatutoryHolidays(year int) []Suggestion {
	solar := func(m, d int, label string) Suggestion {
		return Suggestion{Day: time.Date(year, time.Month(m), d, 0, 0, 0, 0, time.UTC), Label: label, Kind: KindOff}
	}
	tet := lunarToJD(1, 1, year)
	lastMonthDays := tet - lunarToJD(1, 12, year-1)
	eve := "Cuối tháng Chạp"
	if lastMonthDays == 29 || lastMonthDays == 30 {
		eve = fmt.Sprintf("%d tháng Chạp", lastMonthDays)
	}
	out := []Suggestion{solar(1, 1, "Tết Dương lịch")}
	out = append(out, Suggestion{Day: dateOf(tet - 1), Label: "Tết Nguyên đán", LunarLabel: ptr(eve), Kind: KindOff})
	for i := 0; i < 4; i++ {
		out = append(out, Suggestion{Day: dateOf(tet + i), Label: "Tết Nguyên đán", LunarLabel: ptr(fmt.Sprintf("Mùng %d Tết", i+1)), Kind: KindOff})
	}
	out = append(out,
		Suggestion{Day: dateOf(lunarToJD(10, 3, year)), Label: "Giỗ Tổ Hùng Vương", LunarLabel: ptr("10 tháng 3"), Kind: KindOff},
		solar(4, 30, "Ngày Chiến thắng"),
		solar(5, 1, "Quốc tế Lao động"),
		solar(9, 2, "Quốc khánh"),
		solar(9, 3, "Quốc khánh (ngày liền kề, theo thông báo năm)"),
	)
	return out
}

// SuggestHolidays proposes the statutory holidays of a year plus the other holidays of the previous year
// (e.g. the industry's own day) on the same date, marking days the year already has.
func (s *Service) SuggestHolidays(c context.Context, year int) ([]Suggestion, error) {
	if year < 1801 || year > 2199 {
		return nil, invalid("year", "range")
	}
	in := func(y int) ([]Holiday, error) {
		return s.repo.ListHolidays(c, time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC))
	}
	existing, e := in(year)
	if e != nil {
		return nil, e
	}
	prev, e := in(year - 1)
	if e != nil {
		return nil, e
	}
	out := StatutoryHolidays(year)
	statutory := map[string]bool{}
	for _, x := range append(StatutoryHolidays(year-1), out...) {
		statutory[x.Label] = true
	}
	for _, h := range prev {
		if statutory[h.Label] || (h.Day.Month() == time.February && h.Day.Day() == 29) {
			continue
		}
		out = append(out, Suggestion{Day: time.Date(year, h.Day.Month(), h.Day.Day(), 0, 0, 0, 0, time.UTC), Label: h.Label, LunarLabel: h.LunarLabel, Kind: h.Kind})
	}
	have := map[string]bool{}
	for _, h := range existing {
		have[h.Day.Format("2006-01-02")] = true
	}
	for i := range out {
		out[i].Exists = have[out[i].Day.Format("2006-01-02")]
	}
	return out, nil
}
