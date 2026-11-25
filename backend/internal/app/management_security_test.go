package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/modules/rbac/rbachttp"
)

// P06.5 security acceptance tests for the management routes, sent through the
// real NewRouter with the real Identity Auth() and CSRF(), the real
// rbac.AuthorizationService and the real management service over the
// in-memory repository of management_fake_test.go. No test here needs a
// database.

// mgmtSecurityOptions swaps the repository or the permission checker of a
// fixture for a faulty one. A nil field keeps the in-memory one.
type mgmtSecurityOptions struct {
	repo    func(*mgmtDB) management.Repository
	checker func(*mgmtDB) rbac.PermissionChecker
}

// newMgmtSecurityFixture is newMgmtFixture with a log destination and
// optional faulty collaborators. The logger records at debug level as JSON so
// every event the middleware writes is visible to the leak checks.
func newMgmtSecurityFixture(t *testing.T, logs io.Writer, opts mgmtSecurityOptions, setup func(*mgmtDB) []string) mgmtFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := newMgmtDB()
	f := mgmtFixture{db: db, mcheck: &mgmtChecker{db: db}}
	f.role = db.addRole("Support", "content.read")
	f.user = db.addUser(2, true)
	f.otherID = db.addUser(3, true, mgmtAdminRole)
	var actorRoles []string
	if setup != nil {
		actorRoles = setup(db)
	}
	db.addUser(1, true, actorRoles...)
	var checker rbac.PermissionChecker = f.mcheck
	if opts.checker != nil {
		checker = opts.checker(db)
	}
	var repo management.Repository = db
	if opts.repo != nil {
		repo = opts.repo(db)
	}
	auth := mgmtAuth()
	authz := rbac.NewAuthorizationService(checker)
	contentRepo := &authTestContentRepo{}
	contents := contenthttp.New(content.NewService(contentRepo), auth.Auth(), auth.CSRF(), authz)
	manage := rbachttp.NewManagementHandler(management.NewService(repo), auth.Auth(), auth.CSRF(), authz)
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	router := NewRouter(logger, pingFunc(func(context.Context) error { return nil }), time.Second, auth, contents, manage)
	f.authTestFixture = authTestFixture{router: router, repo: contentRepo}
	f.cookie = &http.Cookie{Name: "golang_core_session", Value: mgmtSessionToken}
	f.token = mgmtCSRFToken
	return f
}

func newMgmtAdminSecurityFixture(t *testing.T, logs io.Writer, opts mgmtSecurityOptions) mgmtFixture {
	t.Helper()
	return newMgmtSecurityFixture(t, logs, opts, func(*mgmtDB) []string { return []string{mgmtAdminRole} })
}

// mgmtDriverError is what a PostgreSQL failure looks like to the code: a
// wrapped *pgconn.PgError whose message, detail, hint and location name SQL,
// a table and a column. Only SQLSTATE and the constraint name may ever be logged.
func mgmtDriverError() error {
	return fmt.Errorf("query failed: %w", &pgconn.PgError{
		Severity: "ERROR", Code: "22P02", Message: mgmtErrDriver.Error(),
		Detail: "SECRET-DETAIL key (email)=(user@example.com)", Hint: "SECRET-HINT", Where: "SECRET-WHERE select 1",
		SchemaName: "public", TableName: "users", ColumnName: "password_hash", ConstraintName: "users_email_key",
	})
}

// mgmtFailingChecker answers with an error and allowed=true, which must not matter.
type mgmtFailingChecker struct {
	err   error
	calls int
}

func (c *mgmtFailingChecker) UserHasPermission(context.Context, string, rbac.Permission) (bool, error) {
	c.calls++
	return true, c.err
}

// mgmtFaultRepo wraps the in-memory repository and fails one transaction
// operation. Writes are applied first and fail afterwards, so a missing
// rollback shows as changed state.
type mgmtFaultRepo struct {
	db  *mgmtDB
	op  string
	err error
}

func (r mgmtFaultRepo) InManagementTx(ctx context.Context, fn func(management.Tx) error) error {
	return r.db.InManagementTx(ctx, func(tx management.Tx) error {
		return fn(mgmtFaultTx{Tx: tx, op: r.op, err: r.err})
	})
}

type mgmtFaultTx struct {
	management.Tx
	op  string
	err error
}

func (t mgmtFaultTx) fail(op string) error {
	if t.op == op {
		return t.err
	}
	return nil
}

func (t mgmtFaultTx) ListRoles(ctx context.Context) ([]management.Role, error) {
	if err := t.fail("ListRoles"); err != nil {
		return nil, err
	}
	return t.Tx.ListRoles(ctx)
}

func (t mgmtFaultTx) UserRoles(ctx context.Context, userID string) ([]management.Role, error) {
	if err := t.fail("UserRoles"); err != nil {
		return nil, err
	}
	return t.Tx.UserRoles(ctx, userID)
}

func (t mgmtFaultTx) InsertRole(ctx context.Context, name, description string) (string, error) {
	id, err := t.Tx.InsertRole(ctx, name, description)
	if err != nil {
		return "", err
	}
	return id, t.fail("InsertRole")
}

func (t mgmtFaultTx) UpdateRole(ctx context.Context, id string, name, description *string) error {
	if err := t.Tx.UpdateRole(ctx, id, name, description); err != nil {
		return err
	}
	return t.fail("UpdateRole")
}

func (t mgmtFaultTx) DeleteRole(ctx context.Context, id string) error {
	if err := t.Tx.DeleteRole(ctx, id); err != nil {
		return err
	}
	return t.fail("DeleteRole")
}

func (t mgmtFaultTx) ReplaceRolePermissions(ctx context.Context, roleID string, names []string) error {
	if err := t.Tx.ReplaceRolePermissions(ctx, roleID, names); err != nil {
		return err
	}
	return t.fail("ReplaceRolePermissions")
}

func (t mgmtFaultTx) HasPermission(ctx context.Context, userID string, p rbac.Permission) (bool, error) {
	if err := t.fail("HasPermission"); err != nil {
		return false, err
	}
	return t.Tx.HasPermission(ctx, userID, p)
}

func (t mgmtFaultTx) ReplaceUserRoles(ctx context.Context, userID string, roleIDs []string) error {
	if err := t.Tx.ReplaceUserRoles(ctx, userID, roleIDs); err != nil {
		return err
	}
	return t.fail("ReplaceUserRoles")
}

func (t mgmtFaultTx) ActiveAdminCount(ctx context.Context) (int, error) {
	n, err := t.Tx.ActiveAdminCount(ctx)
	if err != nil {
		return 0, err
	}
	return n, t.fail("ActiveAdminCount")
}

// Strings that must never appear in a response body.
var mgmtBodyForbidden = []string{
	"SECRET", "select", "password_hash", "users_email_key", "22P02", "pgconn", "query failed",
	"sqlstate", "cause_type", "constraint", "user@example.com", mgmtSessionToken, mgmtCSRFToken, "golang_core_session",
}

// Strings that must never appear in a log line: driver text, SQL, credentials
// and request data. The SQLSTATE and constraint name are allowed there.
var mgmtLogForbidden = []string{
	"SECRET", "select", "password_hash", "query failed", "user@example.com",
	mgmtSessionToken, mgmtCSRFToken, "golang_core_session", "LEAKMARKER",
}

func requireNoneOf(t *testing.T, what, text string, forbidden []string, extra ...string) {
	t.Helper()
	for _, s := range append(slices.Clone(forbidden), extra...) {
		if strings.Contains(text, s) {
			t.Fatalf("%s contains %q: %s", what, s, text)
		}
	}
}

// requireSanitized500 checks the 500 envelope, its message and that the body
// carries no diagnostics.
func requireSanitized500(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	requireError(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
	if !strings.Contains(response.Body.String(), `"message":"Internal server error"`) {
		t.Fatalf("500 message is not the generic one: %s", response.Body.String())
	}
	requireNoneOf(t, "response body", response.Body.String(), mgmtBodyForbidden)
}

// requireDiagnosticLogs checks the log carries the allowed diagnostics of the
// driver error and nothing else from it.
func requireDiagnosticLogs(t *testing.T, logs string, extra ...string) {
	t.Helper()
	requireNoneOf(t, "log output", logs, mgmtLogForbidden, extra...)
	for _, want := range []string{`"sqlstate":"22P02"`, `"constraint":"users_email_key"`, `"cause_type":"*pgconn.PgError"`} {
		if !strings.Contains(logs, want) {
			t.Fatalf("log lacks diagnostic %s: %s", want, logs)
		}
	}
}

// contentRoutesForFailClosed are Content routes added to the authorizer fault
// test: Content shares the authorizer with the management API.
var contentRoutesForFailClosed = []mgmtRoute{
	{"GET contents", http.MethodGet, "/api/v1/contents", "", rbac.ContentRead, http.StatusOK},
	{"POST contents", http.MethodPost, "/api/v1/contents", authTestBody, rbac.ContentCreate, http.StatusCreated},
}

// TestManagementAuthorizerErrorFailsClosedWithoutLeak: when the permission
// lookup fails, every management and Content route answers 500 even though
// the faulty checker also says allowed. The handler never runs, nothing
// changes, and neither the body nor the log shows SQL, driver text, a
// credential or request data.
func TestManagementAuthorizerErrorFailsClosedWithoutLeak(t *testing.T) {
	routes := append(slices.Clone(mgmtRoutes), contentRoutesForFailClosed...)
	for _, r := range routes {
		t.Run(r.name, func(t *testing.T) {
			var logs bytes.Buffer
			checker := &mgmtFailingChecker{err: mgmtDriverError()}
			f := newMgmtAdminSecurityFixture(t, &logs, mgmtSecurityOptions{
				checker: func(*mgmtDB) rbac.PermissionChecker { return checker },
			})
			before := f.db.snapshot()
			response := f.call(r.method, f.path(r), strings.ReplaceAll(r.body, `"New"`, `"LEAKMARKER-role"`))
			requireSanitized500(t, response)
			if checker.calls != 1 {
				t.Fatalf("checker asked %d time(s), want 1", checker.calls)
			}
			if len(f.db.calls) != 0 || len(f.repo.items) != 0 {
				t.Fatalf("handler ran: repository calls %v, contents %d", f.db.calls, len(f.repo.items))
			}
			requireNoChange(t, f, before)
			requireDiagnosticLogs(t, logs.String(), f.role, f.user, mgmtActorID)
		})
	}
}

// TestManagementRepositoryErrorFailsClosedWithoutLeak: a failing transaction
// is 500 on every route that reads or writes the database. GET /permissions
// reads the code catalog only and still answers 200.
func TestManagementRepositoryErrorFailsClosedWithoutLeak(t *testing.T) {
	for _, r := range mgmtRoutes {
		t.Run(r.name, func(t *testing.T) {
			var logs bytes.Buffer
			f := newMgmtAdminSecurityFixture(t, &logs, mgmtSecurityOptions{
				repo: func(*mgmtDB) management.Repository { return mgmtFailingRepo{err: mgmtDriverError()} },
			})
			before := f.db.snapshot()
			response := f.call(r.method, f.path(r), strings.ReplaceAll(r.body, `"New"`, `"LEAKMARKER-role"`))
			if r.name == "GET permissions" {
				requireAuthTestStatus(t, response, http.StatusOK)
				requireNoneOf(t, "log output", logs.String(), mgmtLogForbidden, "sqlstate")
				return
			}
			requireSanitized500(t, response)
			requireNoChange(t, f, before)
			requireDiagnosticLogs(t, logs.String(), f.role, f.user, mgmtActorID)
		})
	}
}

// TestManagementFailureInsideTransactionRollsBackWithoutLeak: the failing
// operation comes after earlier writes of the same request. The answer is a
// sanitized 500 and the in-memory state equals the state before the request.
func TestManagementFailureInsideTransactionRollsBackWithoutLeak(t *testing.T) {
	adminBody := `{"roles":["` + mgmtAdminRole + `"]}`
	viewerBody := `{"roles":["` + mgmtViewerRole + `"]}`
	for _, tc := range []struct {
		op, method, path, body string
	}{
		{"ListRoles", http.MethodGet, "/api/v1/roles", ""},
		{"UserRoles", http.MethodGet, "/api/v1/users/{user}/roles", ""},
		{"InsertRole", http.MethodPost, "/api/v1/roles", `{"name":"LEAKMARKER-role"}`},
		{"UpdateRole", http.MethodPatch, "/api/v1/roles/{role}", `{"description":"LEAKMARKER"}`},
		{"DeleteRole", http.MethodDelete, "/api/v1/roles/{role}", ""},
		{"ReplaceRolePermissions", http.MethodPut, "/api/v1/roles/{role}/permissions", `{"permissions":["roles.read"]}`},
		{"HasPermission", http.MethodPut, "/api/v1/users/{user}/roles", adminBody},
		{"ReplaceUserRoles", http.MethodPut, "/api/v1/users/{user}/roles", viewerBody},
		{"ActiveAdminCount", http.MethodPut, "/api/v1/users/{user}/roles", viewerBody},
	} {
		t.Run(tc.op, func(t *testing.T) {
			var logs bytes.Buffer
			f := newMgmtAdminSecurityFixture(t, &logs, mgmtSecurityOptions{
				repo: func(db *mgmtDB) management.Repository {
					return mgmtFaultRepo{db: db, op: tc.op, err: mgmtDriverError()}
				},
			})
			before := f.db.snapshot()
			route := mgmtRoute{path: tc.path}
			requireSanitized500(t, f.call(tc.method, f.path(route), tc.body))
			requireNoChange(t, f, before)
			if len(f.db.userRoles[f.user]) != 0 {
				t.Fatalf("roles of the target user changed: %v", f.db.userRoles[f.user])
			}
			requireDiagnosticLogs(t, logs.String(), f.role, f.user, mgmtActorID)
		})
	}
}

// TestManagementLogsHoldNoCredentialsOrRequestData: whatever the outcome
// (success, validation, 401, 403, 404, 409), the log has no session token, CSRF
// token, cookie, e-mail, request body or path id.
func TestManagementLogsHoldNoCredentialsOrRequestData(t *testing.T) {
	var logs bytes.Buffer
	f := newMgmtAdminSecurityFixture(t, &logs, mgmtSecurityOptions{})
	used := f.db.addRole("Used")
	f.db.addUser(7, true, used)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, "/api/v1/roles", "", http.StatusOK},
		{http.MethodPost, "/api/v1/roles", `{"name":"LEAKMARKER-role","description":"LEAKMARKER"}`, http.StatusCreated},
		{http.MethodPost, "/api/v1/roles", `{"name":"LEAKMARKER-"`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/roles", `{"name":"admin"}`, http.StatusConflict},
		{http.MethodPatch, mgmtRolePath(f.role), `{"description":"LEAKMARKER"}`, http.StatusOK},
		{http.MethodPatch, mgmtRolePath(mgmtAdminRole), `{"description":"LEAKMARKER"}`, http.StatusForbidden},
		{http.MethodPut, mgmtRolePath(mgmtUID(999)) + "/permissions", `{"permissions":[]}`, http.StatusNotFound},
		{http.MethodPut, mgmtRolePath(f.role) + "/permissions", `{"permissions":["LEAKMARKER"]}`, http.StatusBadRequest},
		{http.MethodDelete, mgmtRolePath(used), "", http.StatusConflict},
		{http.MethodPut, mgmtUserRolesPath(mgmtActorID), `{"roles":["LEAKMARKER"]}`, http.StatusBadRequest},
		{http.MethodPut, mgmtUserRolesPath(mgmtActorID), `{"roles":[]}`, http.StatusForbidden},
		{http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["` + f.role + `"]}`, http.StatusOK},
		{http.MethodGet, mgmtUserRolesPath(f.user), "", http.StatusOK},
	} {
		requireAuthTestStatus(t, f.call(tc.method, tc.path, tc.body), tc.status)
	}
	// 401 and CSRF/Origin 403 with the credentials in the request.
	requireAuthTestStatus(t, f.do(http.MethodGet, "/api/v1/roles", "", nil, nil), http.StatusUnauthorized)
	requireAuthTestStatus(t, f.do(http.MethodPost, "/api/v1/roles", `{"name":"LEAKMARKER"}`, f.cookie,
		map[string]string{"X-CSRF-Token": "wrong-" + f.token, "Origin": authTestOrigin}), http.StatusForbidden)
	requireAuthTestStatus(t, f.do(http.MethodPost, "/api/v1/roles", `{"name":"LEAKMARKER"}`, f.cookie,
		map[string]string{"X-CSRF-Token": f.token, "Origin": "https://evil.example.test"}), http.StatusForbidden)
	if logs.Len() == 0 {
		t.Fatal("no log output to inspect")
	}
	requireNoneOf(t, "log output", logs.String(), mgmtLogForbidden, f.role, f.user, used, mgmtActorID, mgmtAdminRole, "evil.example.test")
}

// TestManagementAuthIsCheckedBeforeCSRFAndAuthorization: on every write route,
// a request without a valid session is 401, not 403, whatever its CSRF and
// Origin headers say, and the authorizer is never asked.
func TestManagementAuthIsCheckedBeforeCSRFAndAuthorization(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	badSession := &http.Cookie{Name: f.cookie.Name, Value: strings.Repeat("A", len(f.cookie.Value))}
	for _, r := range mgmtRoutes {
		if !r.write() {
			continue
		}
		for _, tc := range []struct {
			name    string
			cookie  *http.Cookie
			headers map[string]string
		}{
			{"no session, no CSRF, no Origin", nil, map[string]string{}},
			{"no session, wrong CSRF, foreign Origin", nil, map[string]string{"X-CSRF-Token": "wrong", "Origin": "https://evil.example.test"}},
			{"unknown session, valid CSRF and Origin", badSession, map[string]string{"X-CSRF-Token": f.token, "Origin": authTestOrigin}},
			{"unknown session, no CSRF, no Origin", badSession, map[string]string{}},
		} {
			t.Run(r.name+" "+tc.name, func(t *testing.T) {
				tc.headers["Content-Type"] = "application/json"
				requireError(t, f.do(r.method, f.path(r), r.body, tc.cookie, tc.headers), http.StatusUnauthorized, "UNAUTHORIZED")
			})
		}
	}
	if f.mcheck.calls != 0 || len(f.db.calls) != 0 {
		t.Fatalf("authorizer asked %d time(s), repository called %v", f.mcheck.calls, f.db.calls)
	}
	requireNoChange(t, f, before)
}

// mgmtHexID returns an id that contains hex letters, so changing its letter
// case changes the string. The ids of the in-memory fixtures are digits only,
// where upper-casing is a no-op and proves nothing.
func mgmtHexID(n int) string { return fmt.Sprintf("abcdef%02x-0000-4000-8000-0000000000ab", n) }

// rekeyRole gives a role another id everywhere the in-memory state uses it.
func (db *mgmtDB) rekeyRole(oldID, newID string) {
	r := db.roles[oldID]
	delete(db.roles, oldID)
	r.ID = newID
	db.roles[newID] = r
	for _, held := range db.userRoles {
		if held[oldID] {
			delete(held, oldID)
			held[newID] = true
		}
	}
}

func (db *mgmtDB) addRoleWithID(id, name string, perms ...string) string {
	db.addRole(name, perms...)
	db.rekeyRole(mgmtUID(db.nextID), id)
	return id
}

func mixedCase(id string) string {
	out := []rune(strings.ToUpper(id))
	for i := range out {
		if i%2 == 1 {
			out[i] = []rune(strings.ToLower(string(out[i])))[0]
		}
	}
	return string(out)
}

// TestManagementEscalationAdminRoleIDInAnyCase: the admin role id is
// recognized however the client writes it, so an actor without both
// management permissions cannot assign admin by changing the letter case. With
// both permissions the same spellings are accepted (control).
func TestManagementEscalationAdminRoleIDInAnyCase(t *testing.T) {
	adminID := mgmtHexID(1)
	spellings := []string{adminID, strings.ToUpper(adminID), mixedCase(adminID)}
	if len(map[string]bool{spellings[0]: true, spellings[1]: true, spellings[2]: true}) != 3 {
		t.Fatalf("spellings do not differ: %v", spellings)
	}
	for _, spelling := range spellings {
		for _, perms := range [][]string{{"users.roles.manage"}, {"users.roles.manage", "roles.read"}} {
			f := newMgmtFixture(t, func(db *mgmtDB) []string { return []string{db.addRole("Manager", perms...)} })
			f.db.rekeyRole(mgmtAdminRole, adminID)
			before := f.db.snapshot()
			requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["`+spelling+`"]}`), http.StatusForbidden, "FORBIDDEN")
			requireError(t, f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["`+mgmtViewerRole+`","`+spelling+`"]}`), http.StatusForbidden, "FORBIDDEN")
			requireNoChange(t, f, before)
		}
		// Control: both permissions make the same request succeed.
		f := newMgmtFixture(t, func(db *mgmtDB) []string {
			return []string{db.addRole("Both", "roles.manage", "users.roles.manage")}
		})
		f.db.rekeyRole(mgmtAdminRole, adminID)
		requireAuthTestStatus(t, f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["`+spelling+`"]}`), http.StatusOK)
		if !f.db.userRoles[f.user][adminID] {
			t.Fatalf("control: admin not assigned with spelling %q", spelling)
		}
	}
}

// TestManagementEscalationSystemRolesInAnyCase: the system role guard also
// holds when the id is written in upper or mixed case.
func TestManagementEscalationSystemRolesInAnyCase(t *testing.T) {
	for i, id := range []string{mgmtAdminRole, mgmtEditorRole, mgmtViewerRole} {
		hex := mgmtHexID(10 + i)
		for _, spelling := range []string{hex, strings.ToUpper(hex), mixedCase(hex)} {
			f := newMgmtAdminFixture(t)
			f.db.rekeyRole(id, hex)
			before := f.db.snapshot()
			for _, tc := range []struct{ method, path, body string }{
				{http.MethodPatch, mgmtRolePath(spelling), `{"description":"changed"}`},
				{http.MethodDelete, mgmtRolePath(spelling), ``},
				{http.MethodPut, mgmtRolePath(spelling) + "/permissions", `{"permissions":["content.read"]}`},
			} {
				requireError(t, f.call(tc.method, tc.path, tc.body), http.StatusForbidden, "FORBIDDEN")
			}
			if f.db.writes != 0 {
				t.Fatalf("%d write calls reached the repository", f.db.writes)
			}
			requireNoChange(t, f, before)
		}
	}
}

// TestManagementEscalationHeldRolePermissionsInAnyCase: an actor cannot edit
// the permissions of any role they hold, however the id is written, and
// holding one role does not block editing another.
func TestManagementEscalationHeldRolePermissionsInAnyCase(t *testing.T) {
	held, alsoHeld := mgmtHexID(20), mgmtHexID(21)
	f := newMgmtFixture(t, func(db *mgmtDB) []string {
		db.addRoleWithID(held, "Manager", "roles.manage", "roles.read")
		db.addRoleWithID(alsoHeld, "Reviewer", "content.read")
		return []string{held, alsoHeld}
	})
	before := f.db.snapshot()
	for _, id := range []string{held, strings.ToUpper(held), mixedCase(held), alsoHeld, strings.ToUpper(alsoHeld)} {
		for _, body := range []string{`{"permissions":["roles.read","content.delete"]}`, `{"permissions":[]}`} {
			requireError(t, f.call(http.MethodPut, mgmtRolePath(id)+"/permissions", body), http.StatusForbidden, "FORBIDDEN")
		}
	}
	requireNoChange(t, f, before)
	// Control: a role the actor does not hold stays editable, in any case.
	free := f.db.addRoleWithID(mgmtHexID(22), "Free", "content.read")
	requireAuthTestStatus(t, f.call(http.MethodPut, mgmtRolePath(strings.ToUpper(free))+"/permissions", `{"permissions":["content.update"]}`), http.StatusOK)
}

// TestManagementIDsAreCaseInsensitive: an upper or mixed case UUID in a path or
// in a body addresses the same role or user, and the response writes the id in
// lower case.
func TestManagementIDsAreCaseInsensitive(t *testing.T) {
	f := newMgmtAdminFixture(t)
	role := f.db.addRoleWithID(mgmtHexID(30), "Hex", "content.read")
	user := mgmtHexID(31)
	f.db.users[user], f.db.userRoles[user] = true, map[string]bool{}
	for _, spelling := range []string{strings.ToUpper(role), mixedCase(role)} {
		patched := decodeRole(t, f.call(http.MethodPatch, mgmtRolePath(spelling), `{"description":"d `+spelling[:2]+`"}`))
		if patched.ID != role {
			t.Fatalf("PATCH id = %q, want lower case %q", patched.ID, role)
		}
		put := decodeRole(t, f.call(http.MethodPut, mgmtRolePath(spelling)+"/permissions", `{"permissions":["content.read"]}`))
		if put.ID != role {
			t.Fatalf("PUT permissions id = %q, want %q", put.ID, role)
		}
		assigned := decodeRoles(t, f.call(http.MethodPut, mgmtUserRolesPath(strings.ToUpper(user)), `{"roles":["`+spelling+`"]}`))
		if len(assigned) != 1 || assigned[0].ID != role {
			t.Fatalf("PUT user roles = %+v, want the role %q", assigned, role)
		}
		got := decodeRoles(t, f.call(http.MethodGet, mgmtUserRolesPath(mixedCase(user)), ""))
		if len(got) != 1 || got[0].ID != role {
			t.Fatalf("GET user roles = %+v, want the role %q", got, role)
		}
		requireAuthTestStatus(t, f.call(http.MethodPut, mgmtUserRolesPath(user), `{"roles":[]}`), http.StatusOK)
	}
	requireAuthTestStatus(t, f.call(http.MethodDelete, mgmtRolePath(strings.ToUpper(role)), ""), http.StatusNoContent)
}

// TestManagementEscalationManagePermissionsNeverReachACustomRole: neither
// roles.manage nor users.roles.manage can be put into a custom role, in any
// spelling, alone or among valid names; no other route carries permissions.
func TestManagementEscalationManagePermissionsNeverReachACustomRole(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	for _, p := range []string{
		"roles.manage", "users.roles.manage", "ROLES.MANAGE", "Users.Roles.Manage", " roles.manage", "roles.manage ",
		"roles.manage\u0000", "roles.manage\n",
	} {
		quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\x00", `\u0000`, "\n", `\n`).Replace(p)
		for _, body := range []string{
			`{"permissions":["` + quoted + `"]}`,
			`{"permissions":["content.read","` + quoted + `","roles.read"]}`,
		} {
			requireError(t, f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions", body), http.StatusBadRequest, "VALIDATION_ERROR", fe("permissions", "oneof"))
		}
	}
	requireNoChange(t, f, before)
	// POST and PATCH ignore a permissions field.
	created := decodeRole(t, f.call(http.MethodPost, "/api/v1/roles", `{"name":"Sneaky","permissions":["roles.manage","users.roles.manage"]}`))
	if len(created.Permissions) != 0 {
		t.Fatalf("POST applied permissions: %v", created.Permissions)
	}
	patched := decodeRole(t, f.call(http.MethodPatch, mgmtRolePath(created.ID), `{"description":"x","permissions":["roles.manage"]}`))
	if len(patched.Permissions) != 0 {
		t.Fatalf("PATCH applied permissions: %v", patched.Permissions)
	}
	// No role other than the admin system role ends up with a management permission.
	for _, r := range decodeRoles(t, f.call(http.MethodGet, "/api/v1/roles", "")) {
		if r.IsSystem {
			continue
		}
		if slices.Contains(r.Permissions, "roles.manage") || slices.Contains(r.Permissions, "users.roles.manage") {
			t.Fatalf("custom role %q holds a management permission: %v", r.Name, r.Permissions)
		}
	}
}

// TestManagementEscalationNoSystemRoleNameForCustomRoles: a custom role cannot
// take a system role name, at creation or by rename, in any letter case or
// with surrounding whitespace.
func TestManagementEscalationNoSystemRoleNameForCustomRoles(t *testing.T) {
	f := newMgmtAdminFixture(t)
	before := f.db.snapshot()
	for _, name := range []string{"admin", "ADMIN", "Admin", "  admin  ", "Editor", "VIEWER", "\tviewer\n"} {
		quoted := strings.NewReplacer("\t", `\t`, "\n", `\n`).Replace(name)
		requireError(t, f.call(http.MethodPost, "/api/v1/roles", `{"name":"`+quoted+`"}`), http.StatusConflict, "CONFLICT")
		requireError(t, f.call(http.MethodPatch, mgmtRolePath(f.role), `{"name":"`+quoted+`"}`), http.StatusConflict, "CONFLICT")
	}
	requireNoChange(t, f, before)
}

// TestManagementEscalationNonAdminOperatorHasNoPath: the most an API-created
// custom role can hold is every permission except the two management ones.
// An actor with that role tries every write route against themselves, their
// own role, another user and the admin role. Every write is refused, and the
// actor's effective permissions and roles are the same afterwards.
func TestManagementEscalationNonAdminOperatorHasNoPath(t *testing.T) {
	var operator string
	f := newMgmtFixture(t, func(db *mgmtDB) []string {
		var perms []string
		for _, d := range rbac.Catalog() {
			if d.Name != rbac.RolesManage && d.Name != rbac.UsersRolesManage {
				perms = append(perms, string(d.Name))
			}
		}
		operator = db.addRole("Operator", perms...)
		return []string{operator}
	})
	effective := func() []string {
		var held []string
		for _, d := range rbac.Catalog() {
			if ok, _ := f.mcheck.UserHasPermission(context.Background(), mgmtActorID, d.Name); ok {
				held = append(held, string(d.Name))
			}
		}
		return held
	}
	wantEffective := effective()
	before := f.db.snapshot()
	adminBody := `{"roles":["` + mgmtAdminRole + `"]}`
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, mgmtUserRolesPath(mgmtActorID), adminBody},
		{http.MethodPut, mgmtUserRolesPath(mgmtActorID), `{"roles":["` + operator + `","` + mgmtAdminRole + `"]}`},
		{http.MethodPut, mgmtUserRolesPath(mgmtActorID), `{"roles":[]}`},
		{http.MethodPut, mgmtUserRolesPath(f.user), adminBody},
		{http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["` + operator + `"]}`},
		{http.MethodPut, mgmtRolePath(operator) + "/permissions", `{"permissions":["roles.read","users.roles.read","content.read","content.create","content.update","content.delete"]}`},
		{http.MethodPut, mgmtRolePath(operator) + "/permissions", `{"permissions":["roles.manage"]}`},
		{http.MethodPut, mgmtRolePath(f.role) + "/permissions", `{"permissions":["content.delete"]}`},
		{http.MethodPut, mgmtRolePath(mgmtAdminRole) + "/permissions", `{"permissions":[]}`},
		{http.MethodPatch, mgmtRolePath(operator), `{"name":"Root"}`},
		{http.MethodPatch, mgmtRolePath(mgmtAdminRole), `{"name":"Root"}`},
		{http.MethodDelete, mgmtRolePath(f.role), ``},
		{http.MethodPost, "/api/v1/roles", `{"name":"Mine","permissions":["roles.manage"]}`},
	} {
		requireError(t, f.call(tc.method, tc.path, tc.body), http.StatusForbidden, "FORBIDDEN")
	}
	if f.db.writes != 0 {
		t.Fatalf("%d write calls reached the repository", f.db.writes)
	}
	requireNoChange(t, f, before)
	if got := effective(); !slices.Equal(got, wantEffective) {
		t.Fatalf("effective permissions changed: %v -> %v", wantEffective, got)
	}
	for _, p := range []string{"roles.manage", "users.roles.manage"} {
		if slices.Contains(wantEffective, p) {
			t.Fatalf("operator holds %s", p)
		}
	}
}

// TestManagementAbsentRoutesContract pins what the management API does not
// offer: no way to read one role, list a role's permissions, list or create
// users, or create, change or delete a permission. Each is 404 or 405 with the
// standard error envelope, for an admin, and none is in the router.
func TestManagementAbsentRoutesContract(t *testing.T) {
	f := newMgmtAdminFixture(t)
	registered := map[string]bool{}
	for _, route := range f.router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, tc := range []struct {
		method, path, route string
		status              int
		code                string
	}{
		{http.MethodGet, "/api/v1/roles/{role}", "GET /api/v1/roles/:id", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodGet, "/api/v1/roles/{role}/permissions", "GET /api/v1/roles/:id/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPost, "/api/v1/roles/{role}/permissions", "POST /api/v1/roles/:id/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPatch, "/api/v1/roles/{role}/permissions", "PATCH /api/v1/roles/:id/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodDelete, "/api/v1/roles/{role}/permissions", "DELETE /api/v1/roles/:id/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPut, "/api/v1/roles/{role}", "PUT /api/v1/roles/:id", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPut, "/api/v1/roles", "PUT /api/v1/roles", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodDelete, "/api/v1/roles", "DELETE /api/v1/roles", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodGet, "/api/v1/users", "GET /api/v1/users", 404, "NOT_FOUND"},
		{http.MethodPost, "/api/v1/users", "POST /api/v1/users", 404, "NOT_FOUND"},
		{http.MethodGet, "/api/v1/users/{user}", "GET /api/v1/users/:id", 404, "NOT_FOUND"},
		{http.MethodDelete, "/api/v1/users/{user}", "DELETE /api/v1/users/:id", 404, "NOT_FOUND"},
		{http.MethodGet, "/api/v1/users/{user}/permissions", "GET /api/v1/users/:id/permissions", 404, "NOT_FOUND"},
		{http.MethodPut, "/api/v1/users/{user}/permissions", "PUT /api/v1/users/:id/permissions", 404, "NOT_FOUND"},
		{http.MethodPost, "/api/v1/users/{user}/roles", "POST /api/v1/users/:id/roles", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPatch, "/api/v1/users/{user}/roles", "PATCH /api/v1/users/:id/roles", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodDelete, "/api/v1/users/{user}/roles", "DELETE /api/v1/users/:id/roles", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPost, "/api/v1/permissions", "POST /api/v1/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPut, "/api/v1/permissions", "PUT /api/v1/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodPatch, "/api/v1/permissions", "PATCH /api/v1/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodDelete, "/api/v1/permissions", "DELETE /api/v1/permissions", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodGet, "/api/v1/permissions/content.read", "GET /api/v1/permissions/:name", 404, "NOT_FOUND"},
		{http.MethodPost, "/api/v1/permissions/content.read", "POST /api/v1/permissions/:name", 404, "NOT_FOUND"},
		{http.MethodDelete, "/api/v1/permissions/content.read", "DELETE /api/v1/permissions/:name", 404, "NOT_FOUND"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			if registered[tc.route] {
				t.Fatalf("route %q is registered", tc.route)
			}
			before := f.db.snapshot()
			path := strings.NewReplacer("{role}", f.role, "{user}", f.user).Replace(tc.path)
			// The router-level 404 and 405 are plain error envelopes without no-store.
			requireAuthTestError(t, f.call(tc.method, path, `{"name":"x","permissions":["content.read"],"roles":[]}`), tc.status, tc.code)
			requireNoChange(t, f, before)
		})
	}
}

// TestManagementRoleObjectTimestampsAreUTC: created_at and updated_at are
// written in UTC (a trailing Z) even when the repository returns another zone.
func TestManagementRoleObjectTimestampsAreUTC(t *testing.T) {
	f := newMgmtAdminFixture(t)
	zone := time.FixedZone("UTC+7", 7*60*60)
	role := f.db.roles[f.role]
	role.CreatedAt = time.Date(2026, 11, 17, 15, 0, 0, 0, zone)
	role.UpdatedAt = time.Date(2026, 11, 17, 16, 30, 0, 0, zone)
	f.db.roles[f.role] = role
	f.db.userRoles[f.user][f.role] = true
	for name, response := range map[string]*httptest.ResponseRecorder{
		"GET /roles":            f.call(http.MethodGet, "/api/v1/roles", ""),
		"GET /users/:id/roles":  f.call(http.MethodGet, mgmtUserRolesPath(f.user), ""),
		"PATCH /roles/:id":      f.call(http.MethodPatch, mgmtRolePath(f.role), `{"description":"same"}`),
		"PUT /roles/:id/perms":  f.call(http.MethodPut, mgmtRolePath(f.role)+"/permissions", `{"permissions":["content.read"]}`),
		"PUT /users/:id/roles":  f.call(http.MethodPut, mgmtUserRolesPath(f.user), `{"roles":["`+f.role+`"]}`),
		"POST /roles (created)": f.call(http.MethodPost, "/api/v1/roles", `{"name":"Zoned"}`),
	} {
		requireNoneOf(t, name, response.Body.String(), nil, "+07:00", "UTC+7")
		if !strings.Contains(response.Body.String(), `Z"`) {
			t.Fatalf("%s: timestamps are not in UTC: %s", name, response.Body.String())
		}
	}
	listed := decodeRoles(t, f.call(http.MethodGet, "/api/v1/roles", ""))
	for _, r := range listed {
		if r.Name == "Support" && (r.CreatedAt != "2026-11-17T08:00:00Z" || !strings.HasSuffix(r.UpdatedAt, "Z")) {
			t.Fatalf("Support timestamps = %s / %s", r.CreatedAt, r.UpdatedAt)
		}
	}
}

func (r mgmtFaultRepo) InMutationTx(ctx context.Context, target string, permissions []rbac.Permission, fn func(management.Tx) error) error {
	return r.InManagementTx(ctx, fn)
}
