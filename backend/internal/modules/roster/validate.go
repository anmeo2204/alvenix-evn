package roster

import (
	"fmt"
	"sort"
	"time"
)

type ValidateInput struct {
	Year, Month, NormDays int
	Assignments           []Assignment
	PrevTail              []Assignment
	OffDays               []OffDay
	Employees             map[string]Employee
	Workdays              map[string]bool
}

func ValidateMonth(in ValidateInput) []Violation {
	var out []Violation
	counts := map[string]int{}
	shifts := map[string][]Assignment{}
	byDay := map[string]map[string]bool{}
	for _, a := range in.PrevTail {
		if a.ShiftCode != "HC" {
			shifts[a.EmployeeID] = append(shifts[a.EmployeeID], a)
		}
	}
	for _, a := range in.Assignments {
		d := a.Date.Format("2006-01-02")
		counts[a.EmployeeID+"|"+d]++
		if byDay[d] == nil {
			byDay[d] = map[string]bool{}
		}
		if counts[a.EmployeeID+"|"+d] > 1 {
			out = append(out, violation("DOUBLE_ASSIGN", a.Date, a.EmployeeID, "một người có nhiều hơn một ca trong ngày"))
		}
		byDay[d][a.ShiftCode] = true
		if a.ShiftCode != "HC" {
			shifts[a.EmployeeID] = append(shifts[a.EmployeeID], a)
		}
		if a.ShiftCode == "HC" && !in.Workdays[d] {
			out = append(out, violation("HC_NOT_WORKDAY", a.Date, a.EmployeeID, "xếp hành chính vào ngày không làm việc"))
		}
		for _, o := range in.OffDays {
			if o.EmployeeID == a.EmployeeID && sameDay(o.Date, a.Date) {
				out = append(out, violation("ASSIGN_ON_OFFDAY", a.Date, a.EmployeeID, "xếp ca vào ngày nghỉ cá nhân"))
				break
			}
		}
	}
	for day := time.Date(in.Year, time.Month(in.Month), 1, 0, 0, 0, 0, time.UTC); day.Month() == time.Month(in.Month); day = day.AddDate(0, 0, 1) {
		codes := byDay[day.Format("2006-01-02")]
		for _, c := range []string{"C11", "C22", "C33"} {
			if !codes[c] {
				out = append(out, violation("SLOT_MISSING", day, "", "thiếu người trực "+c))
			}
		}
	}
	for id, as := range shifts {
		// Dates are sorted so the order and consecutive run checks use calendar days.
		for i := 0; i < len(as); i++ {
			for j := i + 1; j < len(as); j++ {
				if as[j].Date.Before(as[i].Date) {
					as[i], as[j] = as[j], as[i]
				}
			}
		}
		run := 1
		for i := 1; i < len(as); i++ {
			gap := int(as[i].Date.Sub(as[i-1].Date).Hours() / 24)
			if gap == 1 {
				if as[i].ShiftCode <= as[i-1].ShiftCode {
					out = append(out, violation("SHIFT_ORDER", as[i].Date, id, "ca hôm sau phải muộn hơn ca hôm trước"))
				}
				run++
			} else {
				run = 1
			}
			if run > 3 {
				out = append(out, violation("TOO_MANY_CONSECUTIVE", as[i].Date, id, "trực quá 3 ngày liên tiếp"))
			}
		}
	}
	return out
}
func ValidateWarnings(in ValidateInput) []Violation {
	var out []Violation
	work := map[string]int{} // per employee: HC + shifts + comp days
	shiftCounts := map[string]int{}
	shiftPeople := map[string]bool{}
	for id := range in.Employees {
		work[id] = 0
	}
	for _, a := range in.Assignments {
		work[a.EmployeeID]++
		if a.ShiftCode != "HC" {
			shiftCounts[a.EmployeeID]++
			shiftPeople[a.EmployeeID] = true
		}
	}
	for _, o := range in.OffDays {
		if o.Kind == "comp" {
			work[o.EmployeeID]++
		}
	}
	monthStart := time.Date(in.Year, time.Month(in.Month), 1, 0, 0, 0, 0, time.UTC)
	ids := make([]string, 0, len(work))
	for id := range work {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if work[id] != in.NormDays {
			name := id
			if e, ok := in.Employees[id]; ok && e.ShortName != "" {
				name = e.ShortName
			}
			out = append(out, violation("WARN_NORM_DAYS", monthStart, id, fmt.Sprintf("%s có %d công, định mức %d", name, work[id], in.NormDays)))
		}
	}
	// Soft rule: HC the day after C33 is allowed but flagged (it is only added when the employee is short of work days).
	last := map[string]string{}
	for _, a := range append(append([]Assignment{}, in.PrevTail...), in.Assignments...) {
		if a.ShiftCode != "HC" {
			last[a.EmployeeID+"|"+a.Date.Format("2006-01-02")] = a.ShiftCode
		}
	}
	for _, a := range in.Assignments {
		if a.ShiftCode == "HC" && last[a.EmployeeID+"|"+a.Date.AddDate(0, 0, -1).Format("2006-01-02")] == "C33" {
			out = append(out, violation("WARN_HC_AFTER_C33", a.Date, a.EmployeeID, "đi hành chính ngay sau ca C33"))
		}
	}
	var sum, n int
	for id := range shiftPeople {
		sum += shiftCounts[id]
		n++
	}
	if n > 0 {
		avg := float64(sum) / float64(n)
		for id := range shiftPeople {
			if float64(shiftCounts[id]) < avg*0.5 || float64(shiftCounts[id]) > avg*1.5 {
				out = append(out, violation("WARN_BALANCE", time.Date(in.Year, time.Month(in.Month), 1, 0, 0, 0, 0, time.UTC), id, "số ca lệch quá 50% so với trung bình nhóm"))
			}
		}
	}
	return out
}
func violation(c string, d time.Time, id, msg string) Violation {
	return Violation{Code: c, Date: d, EmployeeID: id, Message: msg}
}
