package roster

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// ErrImportInvalid wraps problems found in an uploaded schedule; nothing is written.
var ErrImportInvalid = errors.New("roster import invalid")

type ImportError struct{ Problems []string }

func (e *ImportError) Error() string { return strings.Join(e.Problems, "; ") }
func (e *ImportError) Unwrap() error { return ErrImportInvalid }

// DayShifts holds the short names working C11, C22 and C33 on one day of the month.
type DayShifts struct {
	Day           int
	C11, C22, C33 string
}
type Shortage struct {
	Employee string `json:"employee"`
	Missing  int    `json:"missing"`
}
type ImportResult struct {
	Shifts    int        `json:"shifts"`
	HC        int        `json:"hc"`
	Shortages []Shortage `json:"shortages"`
}

// MonthReplacer is implemented by repositories that can swap a whole month atomically.
type MonthReplacer interface {
	ReplaceMonth(ctx context.Context, from, to time.Time, as []Assignment) error
}

func key(id string, d time.Time) string { return id + "|" + d.Format("2006-01-02") }

// PlanHC adds HC days so each employee reaches norm work days (HC + shifts + comp days).
// It never places HC the day after C33: an employee who runs out of days stays short (reported as a
// shortage and WARN_NORM_DAYS) so the scheduler decides by hand.
func PlanHC(year, month, norm int, shifts []Assignment, ids []string, workdays map[string]bool, offs []OffDay, prev []Assignment) (hc []Assignment, short map[string]int) {
	code := map[string]string{}
	count := map[string]int{}
	for _, a := range append(append([]Assignment{}, prev...), shifts...) {
		code[key(a.EmployeeID, a.Date)] = a.ShiftCode
	}
	for _, a := range shifts {
		count[a.EmployeeID]++
	}
	blocked := map[string]bool{}
	for _, o := range offs {
		blocked[key(o.EmployeeID, o.Date)] = true
		if o.Kind == "comp" {
			count[o.EmployeeID]++
		}
	}
	short = map[string]int{}
	for _, id := range ids {
		type cand struct {
			d       time.Time
			penalty int
		}
		var cands []cand
		for d := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC); d.Month() == time.Month(month); d = d.AddDate(0, 0, 1) {
			if !workdays[d.Format("2006-01-02")] || code[key(id, d)] != "" || blocked[key(id, d)] {
				continue
			}
			p := 0
			switch code[key(id, d.AddDate(0, 0, -1))] {
			case "C33":
				continue
			case "C11", "C22":
				p = 1
			}
			cands = append(cands, cand{d, p})
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].penalty < cands[j].penalty })
		need := norm - count[id]
		if need > len(cands) {
			short[id] = need - len(cands)
			need = len(cands)
		}
		for i := 0; i < need; i++ {
			hc = append(hc, Assignment{EmployeeID: id, ShiftCode: "HC", Date: cands[i].d})
		}
	}
	return hc, short
}

// ImportSchedule replaces the draft month with the uploaded C11/C22/C33 slots and fills in HC days.
func (s *Service) ImportSchedule(ctx context.Context, y, m int, days []DayShifts) (ImportResult, error) {
	start := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	if e := s.editable(ctx, start); e != nil {
		return ImportResult{}, e
	}
	w, ok := s.repo.(MonthReplacer)
	if !ok {
		return ImportResult{}, ErrNotFound
	}
	people, e := s.staff.ActiveOn(ctx, start)
	if e != nil {
		return ImportResult{}, e
	}
	byName := map[string]string{}
	shortName := map[string]string{}
	ids := make([]string, 0, len(people))
	for _, p := range people {
		byName[strings.ToLower(p.ShortName)] = p.ID
		shortName[p.ID] = p.ShortName
		ids = append(ids, p.ID)
	}
	var problems []string
	var shifts []Assignment
	seen := map[string]bool{}
	for _, d := range days {
		date := start.AddDate(0, 0, d.Day-1)
		for _, slot := range []struct{ code, name string }{{"C11", d.C11}, {"C22", d.C22}, {"C33", d.C33}} {
			name := strings.TrimSpace(slot.name)
			if name == "" {
				continue
			}
			id, found := byName[strings.ToLower(name)]
			if !found {
				problems = append(problems, "không tìm thấy nhân viên \""+name+"\" (ngày "+date.Format("02/01")+")")
				continue
			}
			if seen[key(id, date)] {
				problems = append(problems, "\""+name+"\" có hai ca trong ngày "+date.Format("02/01"))
				continue
			}
			seen[key(id, date)] = true
			shifts = append(shifts, Assignment{EmployeeID: id, ShiftCode: slot.code, Date: date})
		}
	}
	if len(problems) > 0 {
		return ImportResult{}, &ImportError{Problems: dedupe(problems)}
	}
	workdays := map[string]bool{}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if workdays[d.Format("2006-01-02")], e = s.cal.IsWorkday(ctx, d); e != nil {
			return ImportResult{}, e
		}
	}
	norm, e := s.cal.NormDays(ctx, y, m)
	if e != nil {
		return ImportResult{}, e
	}
	_, offs, _, e := s.repo.Month(ctx, y, m)
	if e != nil {
		return ImportResult{}, e
	}
	var prev []Assignment
	if l, ok := s.repo.(AssignmentLister); ok {
		if prev, e = l.ListAssignments(ctx, start.AddDate(0, 0, -1), start.AddDate(0, 0, -1)); e != nil {
			return ImportResult{}, e
		}
	}
	hc, short := PlanHC(y, m, norm, shifts, ids, workdays, offs, prev)
	if e = w.ReplaceMonth(ctx, start, end, append(shifts, hc...)); e != nil {
		return ImportResult{}, e
	}
	res := ImportResult{Shifts: len(shifts), HC: len(hc), Shortages: []Shortage{}}
	for id, n := range short {
		res.Shortages = append(res.Shortages, Shortage{Employee: shortName[id], Missing: n})
	}
	sort.Slice(res.Shortages, func(i, j int) bool { return res.Shortages[i].Employee < res.Shortages[j].Employee })
	return res, nil
}

// ResetMonth clears all assignments of a draft month.
func (s *Service) ResetMonth(ctx context.Context, y, m int) error {
	start := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	if e := s.editable(ctx, start); e != nil {
		return e
	}
	w, ok := s.repo.(MonthReplacer)
	if !ok {
		return ErrNotFound
	}
	return w.ReplaceMonth(ctx, start, start.AddDate(0, 1, -1), nil)
}
func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
