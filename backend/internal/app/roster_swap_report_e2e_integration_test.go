package app

import (
	"bytes"
	"net/http"
	"strconv"
	"testing"

	"github.com/xuri/excelize/v2"
)

// E1c part 2: publish, swap requests and rosterreport through the real router.
// Same month and helpers as staff_calendar_roster_e2e_integration_test.go.

type slrAssignment struct {
	ID         string `json:"id"`
	EmployeeID string `json:"employee_id"`
	ShiftCode  string `json:"shift_code"`
	Date       string `json:"date"`
}

type slrSwap struct {
	ID             string  `json:"id"`
	AssignmentID   string  `json:"assignment_id"`
	FromEmployeeID string  `json:"from_employee_id"`
	ToEmployeeID   string  `json:"to_employee_id"`
	ShiftCode      string  `json:"shift_code"`
	Status         string  `json:"status"`
	RequestedBy    string  `json:"requested_by"`
	DecidedBy      *string `json:"decided_by"`
}

type slrFixture struct {
	env           *e2eEnv
	boss, manager *e2eSession
	bossID        string
	mgrID         string
	a, b, c, d    slrEmployee
}

// newSlrFixture builds November 2026 as a draft with: day 2 A C11, B C22, C C33,
// D HC; day 3 A, B and C on HC; Saturday 7 A C11. The boss may do everything;
// the manager only reads and decides swaps.
func newSlrFixture(t *testing.T) slrFixture {
	t.Helper()
	env := e2eSetup(t)
	bossUser := env.newRoleUser(t, "boss@example.test", "scheduler", slrPermissions)
	boss := env.login(t, bossUser)
	mgrUser := env.newRoleUser(t, "manager@example.test", "approver", []string{"roster.read", "roster.approve"})
	f := slrFixture{env: env, boss: boss, manager: env.login(t, mgrUser), bossID: bossUser.id, mgrID: mgrUser.id}
	f.a = env.createEmployee(t, boss, "HR001", "An")
	f.b = env.createEmployee(t, boss, "HR002", "Binh")
	f.c = env.createEmployee(t, boss, "HR003", "Chi")
	f.d = env.createEmployee(t, boss, "HR004", "Dung")
	env.assign(t, boss, "2026-11-02", f.a.ID, "C11")
	env.assign(t, boss, "2026-11-02", f.b.ID, "C22")
	env.assign(t, boss, "2026-11-02", f.c.ID, "C33")
	env.assign(t, boss, "2026-11-02", f.d.ID, "HC")
	env.assign(t, boss, "2026-11-03", f.a.ID, "HC")
	env.assign(t, boss, "2026-11-03", f.b.ID, "HC")
	env.assign(t, boss, "2026-11-03", f.c.ID, "HC")
	env.assign(t, boss, "2026-11-07", f.a.ID, "C11")
	return f
}

func (f slrFixture) publish(t *testing.T) {
	t.Helper()
	var month slrMonth
	f.env.do(f.boss, http.MethodPost, "/calendar/months/2026/11/publish", nil).want(t, http.StatusOK).data(t, &month)
	if month.Status != "published" {
		t.Fatalf("month status = %q after publish, want published", month.Status)
	}
}

// shiftOf returns the shift code of employee on date, read through GET /roster/months.
func (f slrFixture) shiftOf(t *testing.T, date, employeeID string) string {
	t.Helper()
	return f.assignmentOn(t, date, employeeID).ShiftCode
}

func (f slrFixture) assignmentOn(t *testing.T, date, employeeID string) slrAssignment {
	t.Helper()
	var month struct {
		Assignments []slrAssignment `json:"assignments"`
	}
	f.env.do(f.boss, http.MethodGet, "/roster/months/2026/11", nil).want(t, http.StatusOK).data(t, &month)
	for _, a := range month.Assignments {
		if a.EmployeeID == employeeID && a.Date[:10] == date {
			return a
		}
	}
	return slrAssignment{}
}

func (f slrFixture) requestSwap(t *testing.T, assignmentID, to string) slrSwap {
	t.Helper()
	var s slrSwap
	f.env.do(f.boss, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": assignmentID, "to_employee_id": to, "reason": "Viec gia dinh"}).
		want(t, http.StatusCreated).data(t, &s)
	if s.ID == "" || s.Status != "pending" || s.RequestedBy != f.bossID || s.AssignmentID != assignmentID || s.ToEmployeeID != to {
		t.Fatalf("created swap has unexpected content: %+v", s)
	}
	return s
}

func (f slrFixture) swapStatus(t *testing.T, status string) []slrSwap {
	t.Helper()
	var out struct {
		Items []slrSwap `json:"items"`
	}
	f.env.do(f.boss, http.MethodGet, "/roster/swaps?year=2026&month=11&status="+status, nil).want(t, http.StatusOK).data(t, &out)
	return out.Items
}

func TestIntegrationRosterPublishAndSwap(t *testing.T) {
	f := newSlrFixture(t)
	env, boss, manager := f.env, f.boss, f.manager
	a2 := f.assignmentOn(t, "2026-11-02", f.a.ID)
	b2 := f.assignmentOn(t, "2026-11-02", f.b.ID)
	if a2.ID == "" || b2.ID == "" || a2.ShiftCode != "C11" || b2.ShiftCode != "C22" {
		t.Fatal("fixture assignments of day 2 not found")
	}

	// A swap needs a published month.
	env.do(boss, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": a2.ID, "to_employee_id": f.b.ID, "reason": "x"}).
		wantError(t, http.StatusConflict, "CONFLICT", "", "")

	f.publish(t)
	// Direct edits are closed once published.
	env.do(boss, http.MethodPut, "/roster/assignments", map[string]string{"date": "2026-11-04T00:00:00Z", "employee_id": f.a.ID, "shift_code": "C11"}).
		wantError(t, http.StatusConflict, "CONFLICT", "", "")
	env.do(boss, http.MethodDelete, "/roster/assignments?date=2026-11-02&employee_id="+f.a.ID, nil).
		wantError(t, http.StatusConflict, "CONFLICT", "", "")
	if f.shiftOf(t, "2026-11-02", f.a.ID) != "C11" {
		t.Fatal("assignment changed by a rejected edit")
	}

	// Invalid requests: empty reason, self.
	env.do(boss, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": a2.ID, "to_employee_id": f.b.ID, "reason": "  "}).
		wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "", "")
	env.do(boss, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": a2.ID, "to_employee_id": f.a.ID, "reason": "x"}).
		wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "", "")

	// Request, then a second one on the same assignment is a conflict.
	swap := f.requestSwap(t, a2.ID, f.b.ID)
	if swap.FromEmployeeID != f.a.ID || swap.ShiftCode != "C11" {
		t.Fatalf("swap from %s code %s, want An C11", swap.FromEmployeeID, swap.ShiftCode)
	}
	env.do(boss, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": a2.ID, "to_employee_id": f.c.ID, "reason": "x"}).
		wantError(t, http.StatusConflict, "CONFLICT", "", "")
	if got := f.swapStatus(t, "pending"); len(got) != 1 || got[0].ID != swap.ID {
		t.Fatalf("pending swaps = %+v, want only %s", got, swap.ID)
	}

	// The requester can neither approve nor reject; another user cannot cancel.
	env.do(boss, http.MethodPost, "/roster/swaps/"+swap.ID+"/approve", nil).wantError(t, http.StatusConflict, "CONFLICT", "", "")
	env.do(boss, http.MethodPost, "/roster/swaps/"+swap.ID+"/reject", nil).wantError(t, http.StatusConflict, "CONFLICT", "", "")
	env.do(manager, http.MethodPost, "/roster/swaps/"+swap.ID+"/cancel", nil).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
	env.do(manager, http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": b2.ID, "to_employee_id": f.a.ID, "reason": "x"}).
		wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
	if f.shiftOf(t, "2026-11-02", f.a.ID) != "C11" {
		t.Fatal("swap applied without a valid approval")
	}

	// The manager approves: the two same-day shifts are exchanged.
	env.do(manager, http.MethodPost, "/roster/swaps/"+swap.ID+"/approve", nil).want(t, http.StatusOK)
	if got, want := f.shiftOf(t, "2026-11-02", f.a.ID), "C22"; got != want {
		t.Fatalf("An on day 2 = %s, want %s", got, want)
	}
	if got, want := f.shiftOf(t, "2026-11-02", f.b.ID), "C11"; got != want {
		t.Fatalf("Binh on day 2 = %s, want %s", got, want)
	}
	if got := f.shiftOf(t, "2026-11-02", f.c.ID); got != "C33" {
		t.Fatalf("Chi on day 2 = %s, want C33 (untouched)", got)
	}
	done := f.swapStatus(t, "approved")
	if len(done) != 1 || done[0].ID != swap.ID || done[0].DecidedBy == nil || *done[0].DecidedBy != f.mgrID {
		t.Fatalf("approved swap not recorded with its approver: %+v", done)
	}
	// A decided request cannot be decided or cancelled again.
	env.do(manager, http.MethodPost, "/roster/swaps/"+swap.ID+"/approve", nil).wantError(t, http.StatusConflict, "CONFLICT", "", "")
	env.do(boss, http.MethodPost, "/roster/swaps/"+swap.ID+"/cancel", nil).wantError(t, http.StatusConflict, "CONFLICT", "", "")

	// Reject and cancel leave the roster unchanged.
	c2 := f.assignmentOn(t, "2026-11-02", f.c.ID)
	rejected := f.requestSwap(t, c2.ID, f.a.ID)
	env.do(manager, http.MethodPost, "/roster/swaps/"+rejected.ID+"/reject", nil).want(t, http.StatusOK)
	cancelled := f.requestSwap(t, c2.ID, f.a.ID)
	env.do(boss, http.MethodPost, "/roster/swaps/"+cancelled.ID+"/cancel", nil).want(t, http.StatusOK)
	if len(f.swapStatus(t, "rejected")) != 1 || len(f.swapStatus(t, "cancelled")) != 1 || len(f.swapStatus(t, "pending")) != 0 {
		t.Fatal("swap statuses after reject and cancel are wrong")
	}
	if f.shiftOf(t, "2026-11-02", f.c.ID) != "C33" || f.shiftOf(t, "2026-11-02", f.a.ID) != "C22" {
		t.Fatal("roster changed by a rejected or cancelled swap")
	}
	env.do(boss, http.MethodPost, "/roster/swaps/"+e2eUnknownID+"/cancel", nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
}

func TestIntegrationRosterReportStatsAndExport(t *testing.T) {
	f := newSlrFixture(t)
	env, boss := f.env, f.boss
	f.publish(t)
	swap := f.requestSwap(t, f.assignmentOn(t, "2026-11-02", f.a.ID).ID, f.b.ID)
	env.do(f.manager, http.MethodPost, "/roster/swaps/"+swap.ID+"/approve", nil).want(t, http.StatusOK)

	// After the swap: An C22 (day 2) + C11 (Sat 7) + HC; Binh C11 + HC;
	// Chi C33 + HC; Dung HC on day 2 only. No holiday set: norm is 21 weekdays.
	var rows []struct {
		EmployeeID    string  `json:"employee_id"`
		C11           int     `json:"c11"`
		C22           int     `json:"c22"`
		C33           int     `json:"c33"`
		Shifts        int     `json:"shifts"`
		WeekendShifts int     `json:"weekend_shifts"`
		NightShifts   int     `json:"night_shifts"`
		HCDays        int     `json:"hc_days"`
		CompHours     float64 `json:"comp_hours"`
		TotalWork     int     `json:"total_work"`
		NormDays      int     `json:"norm_days"`
		Diff          int     `json:"diff"`
	}
	env.do(boss, http.MethodGet, "/rosterreport/months/2026/11/stats", nil).want(t, http.StatusOK).data(t, &rows)
	if len(rows) != 4 {
		t.Fatalf("stats has %d rows, want 4", len(rows))
	}
	type want struct {
		c11, c22, c33, shifts, weekend, night, hc int
		comp                                      float64
		total                                     int
	}
	wants := map[string]want{
		f.a.ID: {1, 1, 0, 2, 1, 0, 1, 1.25, 3},
		f.b.ID: {1, 0, 0, 1, 0, 0, 1, 0.75, 2},
		f.c.ID: {0, 0, 1, 1, 0, 1, 1, 0.5, 2},
		f.d.ID: {0, 0, 0, 0, 0, 0, 1, 0, 1},
	}
	for _, r := range rows {
		w, ok := wants[r.EmployeeID]
		if !ok {
			t.Fatalf("stats row for unknown employee %s", r.EmployeeID)
		}
		got := want{r.C11, r.C22, r.C33, r.Shifts, r.WeekendShifts, r.NightShifts, r.HCDays, r.CompHours, r.TotalWork}
		if got != w || r.NormDays != 21 || r.Diff != r.TotalWork-r.NormDays {
			t.Fatalf("stats of %s = %+v (norm %d, diff %d), want %+v", r.EmployeeID, got, r.NormDays, r.Diff, w)
		}
	}

	// Export: reopen the workbook and check the cells.
	resp := env.do(boss, http.MethodGet, "/rosterreport/months/2026/11/export", nil).want(t, http.StatusOK)
	if ct := resp.header.Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("export content type = %q", ct)
	}
	xl, err := excelize.OpenReader(bytes.NewReader(resp.body))
	if err != nil {
		t.Fatalf("export is not a readable workbook: %v", err)
	}
	defer xl.Close()
	sheet := xl.GetSheetName(0)
	cell := func(ref string) string {
		v, err := xl.GetCellValue(sheet, ref)
		if err != nil {
			t.Fatalf("read cell %s: %v", ref, err)
		}
		return v
	}
	// Day d is in column d+3 (day 1 = D, 2 = E, 3 = F, 7 = J); totals follow
	// the 30 day columns (AH, AI).
	for ref, want := range map[string]string{"B4": "Mã HSNS", "D4": "01", "E4": "02", "E5": "T2", "J4": "07", "J5": "T7", "AH4": "Tổng công", "AI4": "Số ca đêm", "R2": "Tháng: 11/2026"} {
		if got := cell(ref); got != want {
			t.Fatalf("cell %s = %q, want %q", ref, got, want)
		}
	}
	// Rows are found by HR code in column B; the order is the staff order.
	rowOf := map[string]int{}
	for r := 6; r < 6+4; r++ {
		rowOf[cell("B"+strconv.Itoa(r))] = r
	}
	check := func(hr, ref, want string) {
		t.Helper()
		r, ok := rowOf[hr]
		if !ok {
			t.Fatalf("no row for %s", hr)
		}
		if got := cell(ref + strconv.Itoa(r)); got != want {
			t.Fatalf("%s %s = %q, want %q", hr, ref+strconv.Itoa(r), got, want)
		}
	}
	check("HR001", "C", "Nhan vien An")
	check("HR001", "E", "C22") // day 2, after the swap
	check("HR001", "F", "HC")  // day 3
	check("HR001", "J", "C11") // Saturday 7
	check("HR001", "AH", "3")
	check("HR002", "E", "C11")
	check("HR003", "E", "C33")
	check("HR003", "AI", "1") // one night shift
	check("HR004", "E", "HC")
	check("HR004", "F", "")
	check("HR004", "AH", "1")

	// Invalid month is a validation error; .
	env.do(boss, http.MethodGet, "/rosterreport/months/2026/13/stats", nil).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "", "")
}
