package calendar

import "time"

func NormDays(year, month int, holidays []Holiday) int {
	end := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC)
	kind := map[string]string{}
	for _, h := range holidays {
		kind[h.Day.Format("2006-01-02")] = h.Kind
	}
	n := 0
	for d := 1; d <= end.Day(); d++ {
		day := time.Date(year, time.Month(month), d, 0, 0, 0, 0, time.UTC)
		if Workday(day, kind[day.Format("2006-01-02")]) {
			n++
		}
	}
	return n
}
