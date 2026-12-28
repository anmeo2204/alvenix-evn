package main

import (
	"bytes"
	"context"
	"fmt"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/modules/staff"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fs struct {
	people  map[string]staff.Employee
	fail    bool
	creates int
}

func (f *fs) ByShortNames(context.Context, []string) ([]staff.Employee, error) {
	v := []staff.Employee{}
	for _, e := range f.people {
		v = append(v, e)
	}
	return v, nil
}
func (f *fs) Create(_ context.Context, x staff.CreateInput) (staff.Employee, error) {
	f.creates++
	e := staff.Employee{ID: x.ShortName, ShortName: x.ShortName}
	f.people[strings.ToLower(x.ShortName)] = e
	return e, nil
}

type fc struct{ holidays []calendar.Holiday }

func (*fc) GetOrCreate(context.Context, int, int) (calendar.Month, error) {
	return calendar.Month{Status: calendar.Draft}, nil
}
func (f *fc) ListHolidays(context.Context, time.Time, time.Time) ([]calendar.Holiday, error) {
	return f.holidays, nil
}
func (f *fc) CreateHoliday(_ context.Context, h calendar.Holiday) (calendar.Holiday, error) {
	f.holidays = append(f.holidays, h)
	return h, nil
}

type fr struct {
	assignments []roster.Assignment
	fail        bool
}

func (f *fr) GetMonth(context.Context, int, int) ([]roster.Assignment, []roster.OffDay, []roster.ShiftType, error) {
	return f.assignments, nil, nil, nil
}
func (f *fr) SetAssignment(_ context.Context, d time.Time, id, code string) error {
	if f.fail {
		return fmt.Errorf("slot taken")
	}
	f.assignments = append(f.assignments, roster.Assignment{Date: d, EmployeeID: id, ShiftCode: code})
	return nil
}

func TestParseRows(t *testing.T) {
	people := map[string]employee{"an": {short: "An"}}
	cases := []struct {
		name string
		raw  [][]string
		want string
	}{
		{"missing column", [][]string{{"date", "short", "code"}, {"2026-10-01", "An"}}, "malformed"},
		{"unknown code", [][]string{{"date", "short", "code"}, {"2026-10-01", "An", "ZZ"}}, `"ZZ"`},
		{"unknown name", [][]string{{"date", "short", "code"}, {"2026-10-01", "No", "C11"}}, `"No"`},
		{"duplicate person date", [][]string{{"date", "short", "code"}, {"2026-10-01", "An", "C11"}, {"2026-10-01", "An", "C22"}}, "duplicate"},
		{"outside month", [][]string{{"date", "short", "code"}, {"2026-11-01", "An", "C11"}}, "outside file month"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := parseRows(tc.raw, 10, people)
			got := strings.Join(append(append(append([]string{}, p.problems...), p.unknownCodes...), p.unknownNames...), " ")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %#v, want %q", p, tc.want)
			}
		})
	}
}

func TestApplyIdempotentAndRejected(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "employees.csv"), []byte("hr_code,full_name,short_name\n1,A,A\n"), 0600)
	_ = os.WriteFile(filepath.Join(dir, "2026-01.csv"), []byte("date,short_name,code\n2026-01-01,A,C11\n"), 0600)
	s := &fs{people: map[string]staff.Employee{}}
	c := &fc{}
	r := &fr{}
	var out bytes.Buffer
	if err := apply(context.Background(), dir, s, c, r, &out); err != nil {
		t.Fatal(err)
	}
	if err := apply(context.Background(), dir, s, c, r, &out); err != nil {
		t.Fatal(err)
	}
	if s.creates != 1 || len(r.assignments) != 1 {
		t.Fatalf("creates=%d assignments=%d", s.creates, len(r.assignments))
	}
	r2 := &fr{fail: true}
	out.Reset()
	if err := apply(context.Background(), dir, s, c, r2, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "bị bỏ qua") || !strings.Contains(out.String(), "slot taken") {
		t.Fatalf("missing skip reason: %s", out.String())
	}
}
func TestConfirmNo(t *testing.T) {
	if confirm(strings.NewReader("N\n"), io.Discard) {
		t.Fatal("N confirmed apply")
	}
}

func TestRealRosterFixture(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "docs", "lich-ca", "data")
	// docs/lich-ca holds staff data and is kept out of git: the check only runs where it exists locally.
	if _, err := os.Stat(dir); err != nil {
		t.Skip("docs/lich-ca/data not present (not in git)")
	}
	var b bytes.Buffer
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	done := make(chan struct{})
	go func() { _, _ = io.Copy(&b, r); close(done) }()
	if err := run(dir); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	os.Stdout = old
	<-done
	for month, want := range map[string]int{"01": 0, "02": 0, "03": 1, "04": 0, "05": 1, "06": 0, "07": 0, "08": 1, "09": 5, "10": 0, "11": 0, "12": 0} {
		line := ""
		for _, x := range strings.Split(b.String(), "\n") {
			if strings.HasPrefix(x, "2026-"+month+".csv:") {
				line = x
				break
			}
		}
		if line == "" || !strings.Contains(line, "hard="+itoa(want)+" ") {
			t.Errorf("month %s: got %q, want hard=%d", month, line, want)
		}
	}
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	return string(rune('0' + n))
}
