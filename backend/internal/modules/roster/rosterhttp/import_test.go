package rosterhttp

import (
	"bytes"
	"errors"
	"fmt"
	"golang-core/backend/internal/modules/roster"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func sheet(t *testing.T, days int, firstDateSerial float64) *bytes.Buffer {
	t.Helper()
	f := excelize.NewFile()
	s := f.GetSheetName(0)
	_ = f.SetSheetRow(s, "A3", &[]any{"Ngày", "Thứ", "CA I\nTừ 6h - 14h", "CA II", " ca iii ", "HÀNH CHÍNH"})
	for d := 1; d <= days; d++ {
		cell, _ := excelize.CoordinatesToCellName(1, 3+d)
		row := []any{firstDateSerial + float64(d-1), "T", "An", "Binh", "Chi"}
		if d == 2 {
			row[2] = "" // an empty slot is allowed and read as ""
		}
		_ = f.SetSheetRow(s, cell, &row)
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestParseScheduleReadsThreeShiftColumns(t *testing.T) {
	// 46296 is 2026-10-01 as an Excel serial.
	days, _, err := parseSchedule(sheet(t, 31, 46296), 2026, 10, "")
	if err != nil || len(days) != 31 {
		t.Fatalf("len=%d err=%v", len(days), err)
	}
	if days[0].C11 != "An" || days[0].C22 != "Binh" || days[0].C33 != "Chi" || days[1].C11 != "" {
		t.Fatalf("days=%v", days[:2])
	}
}

func TestParseScheduleRejectsWrongMonthAndShortFile(t *testing.T) {
	if _, _, err := parseSchedule(sheet(t, 31, 46296+31), 2026, 10, ""); err == nil || !strings.Contains(err.Error(), "cần 01/10/2026") {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := parseSchedule(sheet(t, 20, 46296), 2026, 10, ""); err == nil || !strings.Contains(err.Error(), "cần 31") {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := parseSchedule(strings.NewReader("not xlsx"), 2026, 10, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseScheduleHandlesTwoRowHeaderAndHelperColumns(t *testing.T) {
	f := excelize.NewFile()
	sh := f.GetSheetName(0)
	_ = f.SetSheetRow(sh, "A1", &[]any{"", "", "", "Ngày", "Thứ", "CA I", "CA II", "CA III"})
	_ = f.SetSheetRow(sh, "A2", &[]any{"", "", "", "Tháng", "", "Từ 6h - 14h", "Từ 14h - 22h", "Từ 22h - 6h"})
	for d := 1; d <= 31; d++ {
		cell, _ := excelize.CoordinatesToCellName(1, 2+d)
		_ = f.SetSheetRow(sh, cell, &[]any{d + 5, "Thứ Sáu", d - 1, 46296 + float64(d-1), "T", "An", "Binh", "Chi"})
	}
	var b bytes.Buffer
	_ = f.Write(&b)
	days, _, err := parseSchedule(&b, 2026, 10, "")
	if err != nil || len(days) != 31 || days[30].C33 != "Chi" {
		t.Fatalf("len=%d err=%v", len(days), err)
	}
}

func TestParseTextHandlesPastedExcelTable(t *testing.T) {
	var b strings.Builder
	b.WriteString("Ngày\tThứ\t\"CA I\nTừ 6h - 14h\"\tCA II\tCA III\n")
	b.WriteString("Tháng\t\tTừ 6h - 14h\tTừ 14h - 22h\tTừ 22h - 6h\n")
	for d := 1; d <= 31; d++ {
		fmt.Fprintf(&b, "%d Thg 10 26\tT\tAn\tBinh\tChi\n", d)
	}
	days, err := parseText(b.String(), 2026, 10)
	if err != nil || len(days) != 31 || days[0].Day != 1 || days[0].C22 != "Binh" {
		t.Fatalf("len=%d err=%v", len(days), err)
	}
	// Only the three shift columns, no header.
	days, err = parseText(strings.Repeat("An\tBinh\tChi\r\n", 31), 2026, 10)
	if err != nil || len(days) != 31 || days[30].C33 != "Chi" {
		t.Fatalf("headerless: len=%d err=%v", len(days), err)
	}
	for _, bad := range []string{"", "a\tb\tc\td\n", "Ngày\tCA I\tCA II\tCA III\n1\tAn\tBinh\tChi\n"} {
		if _, err := parseText(bad, 2026, 10); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestPublicMessagesExplainRuleRejections(t *testing.T) {
	for _, e := range []error{roster.ErrSlotTaken, roster.ErrHCNotWorkday, roster.ErrOffDay, roster.ErrMonthNotEditable} {
		if publicMessage(e) == "" {
			t.Fatalf("no message for %v", e)
		}
	}
	if !errors.Is(roster.ErrHCNotWorkday, roster.ErrShiftNotAllowed) || publicMessage(roster.ErrShiftNotAllowed) != "" {
		t.Fatal("HC rule must stay a ShiftNotAllowed, and the generic error keeps no message")
	}
}

func TestParseSchedulePicksTheMonthSheet(t *testing.T) {
	f := excelize.NewFile()
	write := func(sheet string, serial float64, first string) {
		if sheet != "Sheet1" {
			_, _ = f.NewSheet(sheet)
		}
		_ = f.SetSheetRow(sheet, "A1", &[]any{"Ngày", "CA I", "CA II", "CA III", "", "Ca I", "Ca II", "Ca III"}) // stats table repeats the headers
		for d := 1; d <= 31; d++ {
			cell, _ := excelize.CoordinatesToCellName(1, 1+d)
			_ = f.SetSheetRow(sheet, cell, &[]any{serial + float64(d-1), first, "B", "C", "", 3, 4, 5})
		}
	}
	_ = f.SetSheetName("Sheet1", "Info")
	_ = f.SetSheetRow("Info", "A1", &[]any{"Nội quy"})
	write("T9", 46296-30, "Sep") // September 2026 starts 30 days before 1 Oct
	write("Tổng hợp", 46296, "Wrong")
	write("T.10", 46296, "Oct")
	var b bytes.Buffer
	_ = f.Write(&b)
	days, sheet, err := parseSchedule(&b, 2026, 10, "")
	if err != nil || sheet != "T.10" || days[0].C11 != "Oct" {
		t.Fatalf("sheet=%q err=%v days0=%v", sheet, err, days)
	}
	for name, want := range map[string]bool{"T10": true, "T.10": true, "Tháng 10": true, "thg 10-2026": true, "T1": false, "T.11": false, "T100": false, "Tong hop": false} {
		if sheetForMonth(name, 10) != want {
			t.Errorf("sheetForMonth(%q)=%v", name, !want)
		}
	}
}

func TestParseScheduleReportsTriedSheets(t *testing.T) {
	f := excelize.NewFile()
	_, _ = f.NewSheet("T9")
	_ = f.SetSheetRow("T9", "A1", &[]any{"CA I", "CA II", "CA III"})
	var b bytes.Buffer
	_ = f.Write(&b)
	_, _, err := parseSchedule(&b, 2026, 10, "")
	if err == nil || !strings.Contains(err.Error(), "Không tìm thấy sheet của tháng 10/2026") || !strings.Contains(err.Error(), "T9") {
		t.Fatalf("err=%v", err)
	}
}

func TestParseScheduleReadsTheChosenSheet(t *testing.T) {
	f := excelize.NewFile()
	for _, name := range []string{"Bản nháp", "Bản chốt"} {
		_, _ = f.NewSheet(name)
		_ = f.SetSheetRow(name, "A1", &[]any{"CA I", "CA II", "CA III"})
		for d := 1; d <= 31; d++ {
			cell, _ := excelize.CoordinatesToCellName(1, 1+d)
			_ = f.SetSheetRow(name, cell, &[]any{name, "B", "C"})
		}
	}
	var b bytes.Buffer
	_ = f.Write(&b)
	raw := b.Bytes()
	days, sheet, err := parseSchedule(bytes.NewReader(raw), 2026, 10, "Bản chốt")
	if err != nil || sheet != "Bản chốt" || days[0].C11 != "Bản chốt" {
		t.Fatalf("sheet=%q err=%v", sheet, err)
	}
	if _, _, err := parseSchedule(bytes.NewReader(raw), 2026, 10, "Không có"); err == nil || !strings.Contains(err.Error(), "Không có") {
		t.Fatalf("err=%v", err)
	}
}
