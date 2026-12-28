package rosterhttp

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const maxImportBytes = 5 << 20

// importSchedule reads the duty schedule xlsx (CA I, CA II, CA III per day) and lets the service fill in HC.
func (h *Handler) importSchedule(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	f, ok := uploaded(c)
	if !ok {
		return
	}
	defer f.Close()
	days, sheet, err := parseSchedule(f, y, m, c.Query("sheet"))
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, err.Error(), err))
		return
	}
	res, err := h.s.ImportSchedule(c.Request.Context(), y, m, days)
	if err != nil {
		fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, struct {
		roster.ImportResult
		Sheet string `json:"sheet"`
	}{res, sheet})
}

// uploaded opens the multipart "file" field, failing the request when it is missing or too large.
func uploaded(c *gin.Context) (io.ReadCloser, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBytes)
	fh, err := c.FormFile("file")
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "Chưa chọn file xlsx hoặc file quá lớn", err))
		return nil, false
	}
	f, err := fh.Open()
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "Không đọc được file", err))
		return nil, false
	}
	return f, true
}

// importSheets lists the workbook's sheets so the user picks one; suggested is the sheet auto-detection would use.
func (h *Handler) importSheets(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	f, ok := uploaded(c)
	if !ok {
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "Không đọc được file", err))
		return
	}
	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, "File không phải xlsx hợp lệ", err))
		return
	}
	sheets := wb.GetSheetList()
	_ = wb.Close()
	_, suggested, _ := parseSchedule(bytes.NewReader(raw), y, m, "")
	httpapi.Success(c, http.StatusOK, gin.H{"sheets": httpapi.NonNil(sheets), "suggested": suggested})
}

// importText accepts a table pasted from Excel (tab-separated text) in {"text": "..."}.
func (h *Handler) importText(c *gin.Context) {
	y, m, ok := params(c)
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Validation, "", nil))
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var in struct {
		Text string `json:"text"`
	}
	if err := httpapi.BindJSON(c, &in); err != nil {
		httpapi.Fail(c, err)
		return
	}
	days, err := parseText(in.Text, y, m)
	if err != nil {
		httpapi.Fail(c, apperror.New(apperror.Validation, err.Error(), err))
		return
	}
	res, err := h.s.ImportSchedule(c.Request.Context(), y, m, days)
	if err != nil {
		fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, res)
}

// findHeader locates the row holding "CA I", "CA II" and "CA III" (and the "Ngày" column, or -1).
func findHeader(rows [][]string) (head, dateCol int, cols [3]int, ok bool) {
	for i, row := range rows {
		found, dc := [3]int{-1, -1, -1}, -1
		for j, cell := range row {
			first, _, _ := strings.Cut(strings.TrimSpace(cell), "\n")
			// Keep the first match: workbooks often repeat "Ca I/II/III" in a stats table on the same row.
			set := func(p *int) {
				if *p < 0 {
					*p = j
				}
			}
			switch strings.ToUpper(strings.Join(strings.Fields(first), " ")) {
			case "NGÀY":
				set(&dc)
			case "CA I":
				set(&found[0])
			case "CA II":
				set(&found[1])
			case "CA III":
				set(&found[2])
			}
		}
		if found[0] >= 0 && found[1] >= 0 && found[2] >= 0 {
			return i, dc, found, true
		}
	}
	return -1, -1, cols, false
}

func daysIn(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// readDays reads one DayShifts per day from rows[first:], using the three shift columns.
func readDays(rows [][]string, first int, cols [3]int, year, month int) ([]roster.DayShifts, error) {
	n := daysIn(year, month)
	if len(rows)-first < n {
		return nil, fmt.Errorf("File chỉ có %d dòng ngày, tháng %d/%d cần %d", len(rows)-first, month, year, n)
	}
	cell := func(row []string, j int) string {
		if j < len(row) {
			return strings.TrimSpace(row[j])
		}
		return ""
	}
	days := make([]roster.DayShifts, 0, n)
	for d := 1; d <= n; d++ {
		row := rows[first+d-1]
		days = append(days, roster.DayShifts{Day: d, C11: cell(row, cols[0]), C22: cell(row, cols[1]), C33: cell(row, cols[2])})
	}
	return days, nil
}

// parseText reads a table copied from Excel. Pasted dates are plain text, so days are taken by row order:
// the last rows of the paste (one per day of the month) are the days. Without a header row, the paste must be exactly the three shift columns.
func parseText(text string, year, month int) ([]roster.DayShifts, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	all, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("Không đọc được dữ liệu đã dán")
	}
	var rows [][]string
	for _, row := range all {
		if strings.TrimSpace(strings.Join(row, "")) != "" {
			rows = append(rows, row)
		}
	}
	n := daysIn(year, month)
	head, _, cols, ok := findHeader(rows)
	if !ok {
		if len(rows) == 0 || len(rows[0]) != 3 {
			return nil, fmt.Errorf("Không tìm thấy dòng tiêu đề CA I, CA II, CA III. Hãy copy cả dòng tiêu đề, hoặc chỉ copy đúng 3 cột ca")
		}
		head, cols = -1, [3]int{0, 1, 2}
	}
	first := head + 1
	if len(rows)-first > n {
		first = len(rows) - n // skips a second header row, e.g. the "Từ 6h - 14h" line
	}
	return readDays(rows, first, cols, year, month)
}

// sheetForMonth matches sheet names such as "T10", "T.10", "Tháng 10", "Thg 10-2026" for the given month.
func sheetForMonth(name string, month int) bool {
	re := regexp.MustCompile(`(?i)^\s*(t|th|thg|thang|tháng)\s*\.?\s*0?` + strconv.Itoa(month) + `(\D.*)?$`)
	return re.MatchString(strings.TrimSpace(name))
}

// parseSchedule reads the duty schedule xlsx and returns the days plus the sheet it used.
// A workbook may hold several sheets (one per month, notes, summaries): sheets named for the month are
// tried first, then any sheet whose date column matches the month. A single-sheet file is read as is.
func parseSchedule(r io.Reader, year, month int, pick string) ([]roster.DayShifts, string, error) {
	wb, err := excelize.OpenReader(r)
	if err != nil {
		return nil, "", fmt.Errorf("File không phải xlsx hợp lệ")
	}
	defer wb.Close()
	sheets := wb.GetSheetList()
	if len(sheets) == 0 {
		return nil, "", fmt.Errorf("File không có sheet nào")
	}
	// The user chose a sheet: read exactly that one.
	if pick != "" {
		if idx, _ := wb.GetSheetIndex(pick); idx < 0 {
			return nil, "", fmt.Errorf("File không có sheet %q", pick)
		}
		days, _, err := parseSheet(wb, pick, year, month)
		if err != nil {
			return nil, "", fmt.Errorf("Sheet %q: %v", pick, err)
		}
		return days, pick, nil
	}
	var named, others []string
	for _, s := range sheets {
		if sheetForMonth(s, month) {
			named = append(named, s)
		} else {
			others = append(others, s)
		}
	}
	var tried []string
	for _, s := range append(named, others...) {
		days, dated, err := parseSheet(wb, s, year, month)
		// Another month's sheet without a date column would parse too, so only trust it when it is named for the month,
		// its dates were checked, or it is the only sheet.
		if err == nil && (dated || sheetForMonth(s, month) || len(sheets) == 1) {
			return days, s, nil
		}
		if err == nil {
			err = fmt.Errorf("không có cột ngày để đối chiếu tháng")
		}
		tried = append(tried, fmt.Sprintf("%s: %v", s, err))
	}
	if len(sheets) == 1 {
		return nil, "", fmt.Errorf("%s", strings.TrimPrefix(tried[0], sheets[0]+": "))
	}
	return nil, "", fmt.Errorf("Không tìm thấy sheet của tháng %d/%d. Đã thử: %s", month, year, strings.Join(tried, "; "))
}

// parseSheet reads one sheet; dated reports whether every day row had a date that matched the month.
func parseSheet(wb *excelize.File, sheet string, year, month int) (days []roster.DayShifts, dated bool, err error) {
	rows, err := wb.GetRows(sheet)
	if err != nil {
		return nil, false, fmt.Errorf("Không đọc được sheet")
	}
	head, dateCol, cols, ok := findHeader(rows)
	if !ok {
		return nil, false, fmt.Errorf("Không tìm thấy dòng tiêu đề CA I, CA II, CA III")
	}
	rawDate := func(line int) (float64, bool) {
		if dateCol < 0 {
			return 0, false
		}
		raw, _ := wb.GetCellValue(sheet, mustCell(dateCol, line), excelize.Options{RawCellValue: true})
		v, e := strconv.ParseFloat(raw, 64)
		return v, e == nil
	}
	// The header can span several rows (e.g. "Ngày" over "Tháng", "CA I" over its hours): data starts at the first row with a date.
	first := head + 1
	for first < len(rows) && first < head+6 {
		if _, ok := rawDate(first); ok || dateCol < 0 {
			break
		}
		first++
	}
	days, err = readDays(rows, first, cols, year, month)
	if err != nil {
		return nil, false, err
	}
	dated = dateCol >= 0
	for d := range days {
		line := first + d
		serial, ok := rawDate(line)
		if !ok {
			dated = false
			continue
		}
		if t, e := excelize.ExcelDateToTime(serial, false); e == nil && (t.Year() != year || int(t.Month()) != month || t.Day() != d+1) {
			return nil, false, fmt.Errorf("Dòng %d là ngày %s, cần %02d/%02d/%d", line+1, t.Format("02/01/2006"), d+1, month, year)
		}
	}
	return days, dated, nil
}
func mustCell(col, row int) string {
	name, _ := excelize.CoordinatesToCellName(col+1, row+1)
	return name
}
