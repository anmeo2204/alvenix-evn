package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTesterParserCSVEdges(t *testing.T) {
	t.Run("BOM CRLF and trailing blank line", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "2026-10.csv")
		data := "\ufeffdate,short_name,code\r\n2026-10-01,An,c11\r\n\r\n"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		raw, err := readCSV(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) != 2 {
			t.Fatalf("readCSV returned %d records, want header and one row: %#v", len(raw), raw)
		}
		p := parseRows(raw, 10, map[string]employee{"an": {short: "An"}})
		if len(p.rows) != 1 || p.rows[0].code != "C11" || len(p.unknownCodes)+len(p.unknownNames)+len(p.problems) != 0 {
			t.Fatalf("BOM/CRLF/case parse = %#v", p)
		}
	})
	t.Run("quoted CSV fields decode escaped quotes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "2026-10.csv")
		data := "date,short_name,code\r\n2026-10-01,\"An \"\"Ace\"\"\",c11\r\n"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		raw, err := readCSV(path)
		if err != nil {
			t.Fatal(err)
		}
		p := parseRows(raw, 10, map[string]employee{"an \"ace\"": {short: "An \"Ace\""}})
		if len(p.rows) != 1 || p.rows[0].short != "An \"Ace\"" || p.rows[0].code != "C11" || len(p.unknownCodes)+len(p.unknownNames)+len(p.problems) != 0 {
			t.Fatalf("quoted field parse = %#v", p)
		}
	})

	people := map[string]employee{"an": {short: "An"}}
	t.Run("trims name whitespace", func(t *testing.T) {
		p := parseRows([][]string{{"date", "short_name", "code"}, {"2026-10-01", " An ", "C11"}}, 10, people)
		if len(p.rows) != 1 || p.rows[0].short != "An" || p.rows[0].code != "C11" || len(p.unknownCodes)+len(p.unknownNames)+len(p.problems) != 0 {
			t.Fatalf("name whitespace parse = %#v", p)
		}
	})
	t.Run("trims shift-code whitespace", func(t *testing.T) {
		p := parseRows([][]string{{"date", "short_name", "code"}, {"2026-10-01", "An", " c11 "}}, 10, people)
		if len(p.rows) != 1 || p.rows[0].code != "C11" || len(p.unknownCodes)+len(p.unknownNames)+len(p.problems) != 0 {
			t.Fatalf("shift-code whitespace parse = %#v", p)
		}
	})
	t.Run("case-insensitive name and shift code", func(t *testing.T) {
		p := parseRows([][]string{{"date", "short_name", "code"}, {"2026-10-01", "aN", "c11"}}, 10, people)
		if len(p.rows) != 1 || p.rows[0].short != "An" {
			t.Fatalf("case-insensitive name/shift parse = %#v", p)
		}
	})

	t.Run("malformed unknown duplicate and outside month are reported", func(t *testing.T) {
		p := parseRows([][]string{
			{"date", "short_name", "code"},
			{"2026-10-01", "An"},
			{"2026-10-02", "An", "ZZ"},
			{"2026-10-03", "Missing", "C11"},
			{"2026-10-04", "An", "C11"},
			{"2026-10-04", "An", "C22"},
			{"2026-11-01", "An", "C11"},
		}, 10, map[string]employee{"an": {short: "An"}})
		if len(p.problems) != 3 || !strings.Contains(strings.Join(p.problems, " "), "duplicate") || len(p.unknownCodes) != 1 || len(p.unknownNames) != 1 {
			t.Fatalf("edge cases parse = %#v", p)
		}
	})
}

func TestTesterConfirmationRequiresY(t *testing.T) {
	for _, input := range []struct {
		name string
		r    io.Reader
		want bool
	}{
		{"yes", strings.NewReader("y\n"), true},
		{"uppercase yes", strings.NewReader("Y\n"), true},
		{"no", strings.NewReader("N\n"), false},
		{"EOF", strings.NewReader(""), false},
	} {
		t.Run(input.name, func(t *testing.T) {
			if got := confirmCount(input.r, io.Discard, 1); got != input.want {
				t.Fatalf("confirmCount = %v, want %v", got, input.want)
			}
		})
	}
}
