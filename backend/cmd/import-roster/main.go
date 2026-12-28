package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang-core/backend/internal/app/wiring"
	"golang-core/backend/internal/config"
	"golang-core/backend/internal/modules/calendar"
	calpg "golang-core/backend/internal/modules/calendar/postgres"
	"golang-core/backend/internal/modules/roster"
	rostpg "golang-core/backend/internal/modules/roster/postgres"
	"golang-core/backend/internal/modules/staff"
	staffpg "golang-core/backend/internal/modules/staff/postgres"
	"golang-core/backend/internal/platform/database"
)

type employee struct{ code, name, short string }
type row struct {
	date        time.Time
	short, code string
	line        int
}
type parsed struct {
	rows                                 []row
	unknownNames, unknownCodes, problems []string
}

func parseRows(raw [][]string, month int, people map[string]employee) parsed {
	p := parsed{}
	seen := map[string]bool{}
	for n, v := range raw[1:] {
		for i := range v {
			v[i] = strings.TrimSpace(strings.TrimPrefix(v[i], "\ufeff"))
		}
		if len(v) != 3 {
			p.problems = append(p.problems, fmt.Sprintf("line %d malformed", n+2))
			continue
		}
		d, err := time.Parse("2006-01-02", v[0])
		if err != nil {
			p.problems = append(p.problems, fmt.Sprintf("line %d invalid date", n+2))
			continue
		}
		if d.Year() != 2026 || int(d.Month()) != month {
			p.problems = append(p.problems, fmt.Sprintf("line %d date outside file month", n+2))
			continue
		}
		short := strings.ToLower(strings.TrimSpace(v[1]))
		x, ok := people[short]
		if !ok {
			p.unknownNames = append(p.unknownNames, fmt.Sprintf("line %d %q", n+2, v[1]))
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(v[2]))
		if code != "C11" && code != "C22" && code != "C33" && code != "HC" {
			p.unknownCodes = append(p.unknownCodes, fmt.Sprintf("line %d %q", n+2, v[2]))
		}
		key := d.Format("2006-01-02") + "|" + short
		if seen[key] {
			p.problems = append(p.problems, fmt.Sprintf("line %d duplicate date/person", n+2))
		}
		seen[key] = true
		p.rows = append(p.rows, row{d, x.short, code, n + 2})
	}
	return p
}

func main() {
	data := flag.String("data", "../docs/lich-ca/data", "CSV data directory")
	applyMode := flag.Bool("apply", false, "write roster data to DATABASE_URL")
	flag.Parse()
	if *applyMode {
		people, err := loadEmployees(*data)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		months, err := loadMonths(*data, people)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		n := 0
		for _, m := range months {
			n += len(m.assignments)
		}
		if !confirmCount(os.Stdin, os.Stdout, n) {
			return
		}
	}
	if *applyMode {
		if err := runApply(*data); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*data); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func confirmCount(r io.Reader, w io.Writer, n int) bool {
	fmt.Fprintf(w, "Ghi %d bản ghi vào DB? [y/N] ", n)
	s, _ := bufio.NewReader(r).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(s), "y")
}

func runApply(dir string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool, err := database.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	cs := calendar.NewService(calpg.New(pool))
	ss := staff.NewService(staffpg.New(pool))
	rs := roster.NewService(rostpg.New(pool), wiring.NewRosterStaffAdapter(ss), wiring.NewRosterCalendarAdapter(cs))
	return apply(ctx, dir, ss, cs, rs, os.Stdout)
}

func readCSV(path string) ([][]string, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	for i := range rows {
		for j := range rows[i] {
			rows[i][j] = strings.TrimSpace(strings.TrimPrefix(rows[i][j], "\ufeff"))
		}
	}
	return rows, err
}
func run(dir string) error {
	empsRaw, e := readCSV(filepath.Join(dir, "employees.csv"))
	if e != nil {
		return e
	}
	temps := map[string]employee{}
	for _, v := range empsRaw[1:] {
		if len(v) != 3 {
			return fmt.Errorf("employees.csv: invalid row")
		}
		x := employee{v[0], v[1], v[2]}
		temps[strings.ToLower(x.short)] = x
	}
	holiday := map[string]bool{}
	if h, e := readCSV(filepath.Join(dir, "holidays.csv")); e == nil {
		for _, v := range h[1:] {
			if len(v) >= 3 && strings.EqualFold(v[2], "true") {
				holiday[v[0]] = true
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "2026-*.csv"))
	var prev []roster.Assignment
	for _, file := range files {
		raw, e := readCSV(file)
		if e != nil {
			return e
		}
		month := 1
		fmt.Sscanf(filepath.Base(file), "2026-%02d.csv", &month)
		p := parseRows(raw, month, temps)
		empIDs := map[string]roster.Employee{}
		for _, r := range p.rows {
			x := temps[strings.ToLower(r.short)]
			empIDs[x.short] = roster.Employee{ID: x.short, ShortName: x.short}
		}
		assign := []roster.Assignment{}
		for _, r := range p.rows {
			assign = append(assign, roster.Assignment{EmployeeID: strings.ToLower(r.short), ShiftCode: r.code, Date: r.date})
		}
		work := map[string]bool{}
		for d := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC); d.Month() == time.Month(month); d = d.AddDate(0, 0, 1) {
			work[d.Format("2006-01-02")] = d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && !holiday[d.Format("2006-01-02")]
		}
		in := roster.ValidateInput{Year: 2026, Month: month, Assignments: assign, PrevTail: prev, Employees: empIDs, Workdays: work}
		hard := roster.ValidateMonth(in)
		warn := roster.ValidateWarnings(in)
		fmt.Printf("%s: records=%d hard=%d warnings=%d unknown_names=%v unknown_codes=%v malformed=%v\n", filepath.Base(file), len(p.rows), len(hard), len(warn), p.unknownNames, p.unknownCodes, p.problems)
		for _, v := range hard {
			fmt.Printf("  %s %s %s %s\n", v.Code, v.Date.Format("2006-01-02"), v.EmployeeID, v.Message)
		}
		for _, v := range warn {
			fmt.Printf("  WARN %s %s %s\n", v.Code, v.EmployeeID, v.Message)
		}
		prev = nil
		for _, a := range assign {
			if a.Date.Day() >= time.Date(2026, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()-2 {
				prev = append(prev, a)
			}
		}
	}
	return nil
}
