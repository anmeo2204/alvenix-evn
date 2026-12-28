package app

import (
	"net/http"
	"testing"

	"golang-core/backend/internal/modules/rbac/rbactest"
)

// E1c basics: staff, calendar and roster through the real router, real
// Auth/CSRF/RBAC and PostgreSQL, on the harness of e2e_harness_integration_test.go.
// Month used: November 2026 (30 days, 21 weekdays).

// slrPermissions is exactly what the local scheduling role needs. The shared
// rbactest.Admin bundle is left alone (it has no rosterreport.*).
var slrPermissions = []string{
	"staff.list", "staff.read", "staff.create", "staff.update",
	"calendar.list", "calendar.read", "calendar.create", "calendar.update", "calendar.publish",
	"roster.list", "roster.read", "roster.update", "roster.swap", "roster.approve",
	"rosterreport.read", "rosterreport.export",
}

// newRoleUser creates a user holding one new non-system role with exactly
// perms. The catalog is registered through the rbactest fixture first.
func (e *e2eEnv) newRoleUser(t *testing.T, email, role string, perms []string) e2eUser {
	t.Helper()
	if _, err := rbactest.Sync(e.ctx, e.pool); err != nil {
		t.Fatalf("rbac catalog sync failed: %v", err)
	}
	u := e.newUser(t, email)
	var roleID string
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO roles (name, description) VALUES ($1::varchar, $1::text) RETURNING id::text`, role).Scan(&roleID); err != nil {
		t.Fatalf("create role failed: %v", err)
	}
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1::uuid, id FROM permissions WHERE name = ANY($2::text[])`, roleID, perms); err != nil {
		t.Fatalf("grant permissions failed: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM role_permissions WHERE role_id = $1::uuid`, roleID); n != len(perms) {
		t.Fatalf("role has %d permissions, want %d (unknown permission name?)", n, len(perms))
	}
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1::uuid, $2::uuid)`, u.id, roleID); err != nil {
		t.Fatalf("grant role failed: %v", err)
	}
	return u
}

type slrEmployee struct {
	ID        string `json:"id"`
	HRCode    string `json:"hr_code"`
	ShortName string `json:"short_name"`
	Active    bool   `json:"active"`
}

type slrMonth struct {
	Year     int    `json:"year"`
	Month    int    `json:"month"`
	NormDays int    `json:"norm_days"`
	Status   string `json:"status"`
}

type slrViolation struct {
	Code       string `json:"code"`
	Date       string `json:"date"`
	EmployeeID string `json:"employee_id"`
}

func (e *e2eEnv) createEmployee(t *testing.T, s *e2eSession, hr, short string) slrEmployee {
	t.Helper()
	var out slrEmployee
	e.do(s, http.MethodPost, "/staff/employees", map[string]string{"hr_code": hr, "full_name": "Nhan vien " + short, "short_name": short}).
		want(t, http.StatusCreated).data(t, &out)
	if out.ID == "" || out.HRCode != hr || out.ShortName != short || !out.Active {
		t.Fatalf("created employee %s has unexpected content", short)
	}
	return out
}

func (e *e2eEnv) assign(t *testing.T, s *e2eSession, date, employeeID, code string) {
	t.Helper()
	e.do(s, http.MethodPut, "/roster/assignments", map[string]string{"date": date + "T00:00:00Z", "employee_id": employeeID, "shift_code": code}).want(t, http.StatusOK)
}

func (e *e2eEnv) violations(t *testing.T, s *e2eSession, y, m string) []slrViolation {
	t.Helper()
	var out struct {
		Violations []slrViolation `json:"violations"`
	}
	e.do(s, http.MethodGet, "/roster/months/"+y+"/"+m+"/validate", nil).want(t, http.StatusOK).data(t, &out)
	return out.Violations
}

func TestIntegrationStaffCalendarRosterBasics(t *testing.T) {
	env := e2eSetup(t)
	boss := env.login(t, env.newRoleUser(t, "boss@example.test", "scheduler", slrPermissions))

	// Four employees through the API; duplicate HR code is a conflict.
	a := env.createEmployee(t, boss, "HR001", "An")
	b := env.createEmployee(t, boss, "HR002", "Binh")
	c := env.createEmployee(t, boss, "HR003", "Chi")
	d := env.createEmployee(t, boss, "HR004", "Dung")
	env.do(boss, http.MethodPost, "/staff/employees", map[string]string{"hr_code": "HR001", "full_name": "Trung", "short_name": "Trung"}).
		wantError(t, http.StatusConflict, "CONFLICT", "", "")
	var staffPage struct {
		Items      []slrEmployee `json:"items"`
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}
	env.do(boss, http.MethodGet, "/staff/employees", nil).want(t, http.StatusOK).data(t, &staffPage)
	if staffPage.Pagination.Total != 4 || len(staffPage.Items) != 4 {
		t.Fatalf("staff list has %d items, total %d, want 4", len(staffPage.Items), staffPage.Pagination.Total)
	}

	// 2026-11-11 is a Wednesday. 21 weekdays minus the holiday gives 20.
	env.do(boss, http.MethodPost, "/calendar/holidays", map[string]any{"day": "2026-11-11T00:00:00Z", "label": "Test holiday"}).want(t, http.StatusCreated)
	var month slrMonth
	env.do(boss, http.MethodGet, "/calendar/months/2026/11", nil).want(t, http.StatusOK).data(t, &month)
	if month.Year != 2026 || month.Month != 11 || month.NormDays != 20 || month.Status != "draft" {
		t.Fatalf("month = %+v, want 2026-11 norm_days 20 draft", month)
	}

	// Monday 2 to Wednesday 4 November. Day 2 and 3 are complete; the
	// rest of the month has no shifts.
	env.assign(t, boss, "2026-11-02", a.ID, "C11")
	env.assign(t, boss, "2026-11-02", b.ID, "C22")
	env.assign(t, boss, "2026-11-02", c.ID, "C33")
	env.assign(t, boss, "2026-11-03", a.ID, "C11") // C11 after C11: SHIFT_ORDER
	env.assign(t, boss, "2026-11-03", b.ID, "C33")
	env.assign(t, boss, "2026-11-03", c.ID, "C22") // C22 after C33: SHIFT_ORDER
	env.assign(t, boss, "2026-11-02", d.ID, "HC")

	var roster struct {
		Assignments []struct{ EmployeeID, ShiftCode string } `json:"assignments"`
		Status      string                                   `json:"status"`
	}
	env.do(boss, http.MethodGet, "/roster/months/2026/11", nil).want(t, http.StatusOK).data(t, &roster)
	if len(roster.Assignments) != 7 || roster.Status != "draft" {
		t.Fatalf("roster has %d assignments (%s), want 7 draft", len(roster.Assignments), roster.Status)
	}

	got := map[string]bool{}
	for _, v := range env.violations(t, boss, "2026", "11") {
		got[v.Code+"|"+v.Date[:10]+"|"+v.EmployeeID] = true
		if v.Code == "SLOT_MISSING" && (v.Date[:10] == "2026-11-02" || v.Date[:10] == "2026-11-03") {
			t.Fatalf("SLOT_MISSING on complete day %s", v.Date)
		}
	}
	for _, want := range []string{
		"SLOT_MISSING|2026-11-04|",
		"SLOT_MISSING|2026-11-30|",
		"SHIFT_ORDER|2026-11-03|" + a.ID,
		"SHIFT_ORDER|2026-11-03|" + c.ID,
	} {
		if !got[want] {
			t.Fatalf("validate did not report %s", want)
		}
	}
	if got["SHIFT_ORDER|2026-11-03|"+b.ID] {
		t.Fatal("B went C22 then C33 and must not be SHIFT_ORDER")
	}
}

func TestIntegrationStaffCalendarRosterAccessControl(t *testing.T) {
	env := e2eSetup(t)
	boss := env.login(t, env.newRoleUser(t, "boss@example.test", "scheduler", slrPermissions))
	// Holds only read permissions: every write and every other module is 403.
	reader := env.login(t, env.newRoleUser(t, "reader@example.test", "reader", []string{"staff.list", "staff.read", "calendar.read", "roster.read"}))
	nobody := env.login(t, env.newUser(t, "nobody@example.test"))
	employee := env.createEmployee(t, boss, "HR001", "An")

	routes := []struct {
		name, method, path string
		body               any
	}{
		{"staff list", http.MethodGet, "/staff/employees", nil},
		{"staff create", http.MethodPost, "/staff/employees", map[string]string{"hr_code": "X1", "full_name": "X", "short_name": "X"}},
		{"holiday list", http.MethodGet, "/calendar/holidays?year=2026", nil},
		{"holiday create", http.MethodPost, "/calendar/holidays", map[string]any{"day": "2026-11-11T00:00:00Z", "label": "H"}},
		{"calendar month", http.MethodGet, "/calendar/months/2026/11", nil},
		{"calendar publish", http.MethodPost, "/calendar/months/2026/11/publish", nil},
		{"roster month", http.MethodGet, "/roster/months/2026/11", nil},
		{"roster validate", http.MethodGet, "/roster/months/2026/11/validate", nil},
		{"roster assign", http.MethodPut, "/roster/assignments", map[string]string{"date": "2026-11-02T00:00:00Z", "employee_id": employee.ID, "shift_code": "C11"}},
		{"roster swap", http.MethodPost, "/roster/swaps", map[string]string{"assignment_id": e2eUnknownID, "to_employee_id": employee.ID}},
		{"report stats", http.MethodGet, "/rosterreport/months/2026/11/stats", nil},
		{"report export", http.MethodGet, "/rosterreport/months/2026/11/export", nil},
	}
	for _, r := range routes {
		t.Run(r.name, func(t *testing.T) {
			// 401: no session and a bogus session cookie.
			env.do(nil, r.method, r.path, r.body).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
			env.do(nil, r.method, r.path, r.body, e2eCookieValue("not-a-session")).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
			// 403: logged in without any permission.
			env.do(nobody, r.method, r.path, r.body).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
			// 403: missing CSRF token on writes, even for the full role.
			if r.method != http.MethodGet {
				env.do(boss, r.method, r.path, r.body, e2eNoCSRF()).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
			}
		})
	}

	// Read-only role: allowed reads, forbidden writes and other modules.
	env.do(reader, http.MethodGet, "/staff/employees", nil).want(t, http.StatusOK)
	env.do(reader, http.MethodGet, "/calendar/months/2026/11", nil).want(t, http.StatusOK)
	env.do(reader, http.MethodGet, "/roster/months/2026/11", nil).want(t, http.StatusOK)
	for _, r := range routes {
		switch r.name {
		case "staff list", "calendar month", "roster month", "roster validate":
			continue
		}
		env.do(reader, r.method, r.path, r.body).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
	}
}
