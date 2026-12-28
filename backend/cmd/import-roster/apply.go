package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/modules/staff"
)

type applyStaff interface {
	ByShortNames(context.Context, []string) ([]staff.Employee, error)
	Create(context.Context, staff.CreateInput) (staff.Employee, error)
}
type applyCalendar interface {
	GetOrCreate(context.Context, int, int) (calendar.Month, error)
	ListHolidays(context.Context, time.Time, time.Time) ([]calendar.Holiday, error)
	CreateHoliday(context.Context, calendar.Holiday) (calendar.Holiday, error)
}
type applyRoster interface {
	GetMonth(context.Context, int, int) ([]roster.Assignment, []roster.OffDay, []roster.ShiftType, error)
	SetAssignment(context.Context, time.Time, string, string) error
}
type applyMonth struct {
	month       int
	assignments []row
	holidays    []calendar.Holiday
}

func loadEmployees(dir string) ([]employee, error) {
	raw, e := readCSV(dir + "/employees.csv")
	if e != nil {
		return nil, e
	}
	out := []employee{}
	for _, v := range raw[1:] {
		if len(v) != 3 {
			return nil, fmt.Errorf("invalid employee row")
		}
		out = append(out, employee{v[0], v[1], v[2]})
	}
	return out, nil
}
func loadMonths(dir string, people []employee) ([]applyMonth, error) {
	by := map[string]employee{}
	for _, p := range people {
		by[strings.ToLower(p.short)] = p
	}
	files, e := filepath.Glob(dir + "/2026-*.csv")
	if e != nil {
		return nil, e
	}
	var hs []calendar.Holiday
	if raw, e := readCSV(dir + "/holidays.csv"); e == nil {
		for _, v := range raw[1:] {
			if len(v) < 3 {
				continue
			}
			d, err := time.Parse("2006-01-02", v[0])
			if err == nil && strings.EqualFold(v[2], "true") {
				hs = append(hs, calendar.Holiday{Day: d, Label: v[1], Kind: "off"})
			}
		}
	}
	out := []applyMonth{}
	for _, f := range files {
		raw, e := readCSV(f)
		if e != nil {
			return nil, e
		}
		m := 1
		fmt.Sscanf(filepath.Base(f), "2026-%02d.csv", &m)
		p := parseRows(raw, m, by)
		x := applyMonth{month: m}
		for _, r := range p.rows {
			x.assignments = append(x.assignments, r)
		}
		for _, h := range hs {
			if int(h.Day.Month()) == m {
				x.holidays = append(x.holidays, h)
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func confirm(r io.Reader, w io.Writer) bool {
	fmt.Fprint(w, "Apply roster data to the database? [y/N] ")
	s, _ := bufio.NewReader(r).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(s), "y")
}
func apply(ctx context.Context, dir string, st applyStaff, cal applyCalendar, rs applyRoster, out io.Writer) error {
	people, err := loadEmployees(dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(people))
	for _, p := range people {
		names = append(names, p.short)
	}
	existing, err := st.ByShortNames(ctx, names)
	if err != nil {
		return err
	}
	byName := map[string]staff.Employee{}
	for _, e := range existing {
		byName[strings.ToLower(e.ShortName)] = e
	}
	for _, p := range people {
		if _, ok := byName[strings.ToLower(p.short)]; !ok {
			e, err := st.Create(ctx, staff.CreateInput{HRCode: p.code, FullName: p.name, ShortName: p.short})
			if err != nil {
				fmt.Fprintf(out, "bị bỏ qua nhân viên %s: %v\n", p.short, err)
				continue
			}
			byName[strings.ToLower(p.short)] = e
		}
	}
	months, err := loadMonths(dir, people)
	if err != nil {
		return err
	}
	for _, m := range months {
		if _, err = cal.GetOrCreate(ctx, 2026, m.month); err != nil {
			return err
		}
		start := time.Date(2026, time.Month(m.month), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		hs, err := cal.ListHolidays(ctx, start, end)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, h := range hs {
			seen[h.Day.Format("2006-01-02")] = true
		}
		for _, h := range m.holidays {
			if !seen[h.Day.Format("2006-01-02")] {
				if _, err = cal.CreateHoliday(ctx, h); err != nil {
					fmt.Fprintf(out, "bị bỏ qua ngày nghỉ %s: %v\n", h.Day.Format("2006-01-02"), err)
				}
			}
		}
		current, _, _, err := rs.GetMonth(ctx, 2026, m.month)
		if err != nil {
			return err
		}
		present := map[string]string{}
		for _, a := range current {
			present[a.Date.Format("2006-01-02")+"|"+a.EmployeeID] = a.ShiftCode
		}
		for _, a := range m.assignments {
			id := byName[strings.ToLower(a.short)].ID
			if id == "" {
				fmt.Fprintf(out, "bị bỏ qua %s %s: nhân viên chưa có\n", a.date.Format("2006-01-02"), a.short)
				continue
			}
			if present[a.date.Format("2006-01-02")+"|"+id] == a.code {
				continue
			}
			if err := rs.SetAssignment(ctx, a.date, id, a.code); err != nil {
				fmt.Fprintf(out, "bị bỏ qua %s %s %s: %v\n", a.date.Format("2006-01-02"), a.short, a.code, err)
			}
		}
	}
	return nil
}
