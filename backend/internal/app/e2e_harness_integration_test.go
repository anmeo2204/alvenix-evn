package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/app/wiring"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/calendar/calendarhttp"
	calendarpg "golang-core/backend/internal/modules/calendar/postgres"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	contentpg "golang-core/backend/internal/modules/content/postgres"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/identityhttp"
	identitypg "golang-core/backend/internal/modules/identity/postgres"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	rbacpg "golang-core/backend/internal/modules/rbac/postgres"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/roster"
	rosterpg "golang-core/backend/internal/modules/roster/postgres"
	"golang-core/backend/internal/modules/roster/rosterhttp"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/modules/rosterreport/rosterreporthttp"
	"golang-core/backend/internal/modules/staff"
	staffpg "golang-core/backend/internal/modules/staff/postgres"
	"golang-core/backend/internal/modules/staff/staffhttp"
	"golang-core/backend/internal/modules/taxonomy"
	taxonomypg "golang-core/backend/internal/modules/taxonomy/postgres"
	"golang-core/backend/internal/modules/taxonomy/taxonomyhttp"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The end-to-end tests in this package run the real router over real
// PostgreSQL. They are opt-in: without IDENTITY_TEST_DATABASE_URL they skip.
// They only apply the Up section of each migration and never run Down.

const (
	// e2eOrigin is the APP_ORIGIN the router under test is configured with.
	e2eOrigin = "http://127.0.0.1:8080"
	// e2eUnknownID is a well-formed UUID that no row has.
	e2eUnknownID = "99999999-9999-4999-8999-999999999999"
)

// e2eMigrations lists migrations in apply order.
var e2eMigrations = []string{
	"../../migrations/20261109000100_identity.sql",
	"../../migrations/20261114000100_content.sql",
	"../../migrations/20261117000100_content_soft_delete.sql",
	"../../migrations/20261117100100_rbac.sql",
	"../../migrations/20261118000100_taxonomy.sql",
	"../../migrations/20261119000100_content_lifecycle.sql",
	"../../migrations/20261120000100_media.sql",
	"../../migrations/20261123000100_content_publish_retry.sql",
	"../../migrations/20261125000100_auth_generation.sql",
	"../../migrations/20261126000100_category_sort_order.sql",
	"../../migrations/20261127000100_taxonomy_split_manage_permissions.sql",
	"../../migrations/20261127000200_media_folder_permissions.sql",
	"../../migrations/20261201000100_staff.sql",
	"../../migrations/20261202000100_calendar.sql",
	"../../migrations/20261203000100_roster.sql",
	"../../migrations/20261203000200_roster_swap_snapshot.sql",
	"../../migrations/20261203000300_roster_assignments_deferrable.sql",
	"../../migrations/20261203000400_roster_swaps_fix.sql",
	"../../migrations/20261204000100_staff_drop_kind_dates.sql",
	"../../migrations/20261205000100_calendar_holiday_kind.sql",
	"../../migrations/20261206000100_user_display_name.sql",
	"../../migrations/20261206000200_user_avatars.sql",
}

// e2eNewSchemaPool skips unless a dedicated local golang_core_test database is
// configured. It works in a disposable random schema and drops exactly that
// schema afterwards. It never creates or drops a database and never touches
// the public schema. The returned pool has search_path set to the new schema;
// no migration is applied yet.
func e2eNewSchemaPool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	connection := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required")
	}
	cfg, err := pgxpool.ParseConfig(connection)
	if err != nil {
		t.Fatal("invalid test database configuration (details hidden)")
	}
	local := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	if cfg.ConnConfig.Database != "golang_core_test" || !local(cfg.ConnConfig.Host) {
		t.Fatal("requires local golang_core_test, never dev/production")
	}
	for _, f := range cfg.ConnConfig.Fallbacks {
		if !local(f.Host) {
			t.Fatal("non-local fallback refused")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	t.Cleanup(cancel)
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("test pool failed")
	}
	t.Cleanup(admin.Close)
	if err = admin.Ping(ctx); err != nil {
		t.Fatal("test database connection failed (details hidden)")
	}
	// Verify actual server identity before any schema mutation. QA must also
	// verify that this account and port are dedicated test resources.
	var database, server, account string
	var port int
	var canCreate bool
	if err := admin.QueryRow(ctx, `SELECT current_database(), host(inet_server_addr()), inet_server_port(), current_user, has_database_privilege(current_user, current_database(), 'CREATE')`).Scan(&database, &server, &port, &account, &canCreate); err != nil {
		t.Fatal("cannot verify test database identity (details hidden)")
	}
	if database != "golang_core_test" || !local(server) || port != int(cfg.ConnConfig.Port) || account != cfg.ConnConfig.User || !canCreate {
		t.Fatal("actual test server identity or schema rights refused")
	}
	schema := pgx.Identifier{"e2e_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("test schema creation failed")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	scoped := cfg.Copy()
	scoped.ConnConfig.RuntimeParams["search_path"] = schema
	scoped.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, scoped)
	if err != nil {
		t.Fatal("scoped test pool failed")
	}
	t.Cleanup(pool.Close)
	return ctx, pool
}

// e2eMigrationUp returns the Goose Up section of one migration file.
func e2eMigrationUp(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read migration")
	}
	up, _, found := strings.Cut(string(raw), "-- +goose Down")
	if !found {
		t.Fatal("missing Down annotation")
	}
	return strings.Replace(up, "-- +goose Up", "", 1)
}

// e2eEnv is the router of cmd/api wired over a schema with all six migrations
// applied and the RBAC catalog bootstrapped by the product code.
type e2eEnv struct {
	ctx      context.Context
	pool     *pgxpool.Pool
	router   http.Handler
	identity *identity.Service
	rbacRepo *rbacpg.Repository
}

// e2eSetup mirrors the composition of cmd/api/main.go.
func e2eSetup(t *testing.T) *e2eEnv {
	t.Helper()
	ctx, pool := e2eNewSchemaPool(t)
	for _, path := range e2eMigrations {
		if _, err := pool.Exec(ctx, e2eMigrationUp(t, path)); err != nil {
			t.Fatalf("migration Up failed for %s: %v", path, err)
		}
	}
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identityService := identity.NewService(identitypg.New(pool), time.Hour)
	contentService := content.NewService(contentpg.New(pool))
	rbacRepo := rbacpg.New(pool)
	authz := rbac.NewAuthorizationService(rbacRepo)
	auth := identityhttp.New(identityService, e2eOrigin, false, authz)
	contentAPI := contenthttp.New(contentService, auth.Auth(), auth.CSRF(), authz)
	rbacAPI := rbachttp.NewManagementHandler(management.NewService(rbacRepo), auth.Auth(), auth.CSRF(), authz)
	categoryAPI := taxonomyhttp.NewCategoryHandler(taxonomy.NewCategoryService(taxonomypg.New(pool)), auth.Auth(), auth.CSRF(), authz)
	tagAPI := taxonomyhttp.NewTagHandler(taxonomy.NewTagService(taxonomypg.New(pool)), auth.Auth(), auth.CSRF(), authz)
	contentLinkAPI := taxonomyhttp.NewContentLinkHandler(taxonomy.NewContentLinkService(taxonomypg.New(pool)), auth.Auth(), auth.CSRF(), authz)
	calendarRepo := calendarpg.New(pool)
	calendarService := calendar.NewService(calendarRepo)
	calendarAPI := calendarhttp.New(calendarService, auth.Auth(), auth.CSRF(), authz)
	staffService := staff.NewService(staffpg.New(pool))
	staffAPI := staffhttp.New(staffService, auth.Auth(), auth.CSRF(), authz)
	rosterService := roster.NewService(rosterpg.New(pool), wiring.NewRosterStaffAdapter(staffService), wiring.NewRosterCalendarAdapter(calendarService))
	rosterAPI := rosterhttp.New(rosterService, auth.Auth(), auth.CSRF(), authz)
	reportAPI := rosterreporthttp.New(rosterreport.NewService(wiring.NewRosterReportReader(rosterService), wiring.NewRosterReportStaff(staffService), wiring.NewRosterReportCalendar(calendarService)), auth.Auth(), authz)
	router := NewRouter(logger, pool, 2*time.Second, auth, contentAPI, rbacAPI, categoryAPI, tagAPI, contentLinkAPI, staffAPI, calendarAPI, rosterAPI, reportAPI)
	return &e2eEnv{ctx: ctx, pool: pool, router: router, identity: identityService, rbacRepo: rbacRepo}
}

// e2eUser is a user created through the identity service. The password lives
// only in memory.
type e2eUser struct {
	id, email, password string
}

// newUser creates an active user without roles through the identity service.
func (e *e2eEnv) newUser(t *testing.T, email string) e2eUser {
	t.Helper()
	password := rand.Text() // 26 characters, longer than the 8 required
	user, err := e.identity.CreateUser(e.ctx, email, password)
	if err != nil {
		t.Fatalf("create user %s failed", email)
	}
	return e2eUser{id: user.ID, email: email, password: password}
}

// bootstrapAdmin registers the catalog, inserts the rbactest fixture roles and
// grants the fixture admin role (the product itself only ships developer).
func (e *e2eEnv) bootstrapAdmin(t *testing.T, email string) {
	t.Helper()
	if err := rbactest.SyncAndGrantAdmin(e.ctx, e.pool, email); err != nil {
		t.Fatalf("rbac bootstrap failed: %v", err)
	}
}

// e2eSession is a logged-in user: the session cookie a browser would send and
// the CSRF token of the login response.
type e2eSession struct {
	user   e2eUser
	cookie *http.Cookie
	csrf   string
}

// login signs in through POST /api/v1/auth/login with the configured Origin.
func (e *e2eEnv) login(t *testing.T, u e2eUser) *e2eSession {
	t.Helper()
	resp := e.do(nil, http.MethodPost, "/auth/login", map[string]string{"email": u.email, "password": u.password})
	resp.want(t, http.StatusOK)
	var data struct {
		User      struct{ ID, Email string } `json:"user"`
		CSRFToken string                     `json:"csrf_token"`
	}
	resp.data(t, &data)
	if data.User.ID != u.id || data.CSRFToken == "" {
		t.Fatalf("login of %s returned an unexpected user or no CSRF token", u.email)
	}
	for _, c := range resp.cookies {
		if c.Name == identityhttp.CookieName && c.Value != "" {
			return &e2eSession{user: u, cookie: c, csrf: data.CSRFToken}
		}
	}
	t.Fatalf("login of %s issued no session cookie", u.email)
	return nil
}

// e2eOption adjusts a request after the defaults were applied.
type e2eOption func(*http.Request)

func e2eNoCSRF() e2eOption { return func(r *http.Request) { r.Header.Del("X-CSRF-Token") } }
func e2eCSRF(token string) e2eOption {
	return func(r *http.Request) { r.Header.Set("X-CSRF-Token", token) }
}
func e2eOriginIs(origin string) e2eOption {
	return func(r *http.Request) { r.Header.Set("Origin", origin) }
}
func e2eNoOrigin() e2eOption { return func(r *http.Request) { r.Header.Del("Origin") } }
func e2eRefererIs(referer string) e2eOption {
	return func(r *http.Request) { r.Header.Set("Referer", referer) }
}
func e2eCookieValue(value string) e2eOption {
	return func(r *http.Request) {
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: identityhttp.CookieName, Value: value})
	}
}

// e2eResp is one recorded response.
type e2eResp struct {
	method, path string
	status       int
	header       http.Header
	body         []byte
	cookies      []*http.Cookie
}

// do sends one request through the router. path is relative to /api/v1 and may
// carry a query. A non-GET request carries the configured Origin; with a
// session it also carries the session cookie and the session's CSRF token. A
// string body is sent as is; any other non-nil body is sent as JSON. It is safe
// to call from several goroutines.
func (e *e2eEnv) do(s *e2eSession, method, path string, body any, opts ...e2eOption) e2eResp {
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			panic("e2e: unmarshalable test body")
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", e2eOrigin)
	}
	if s != nil {
		req.AddCookie(s.cookie)
		if method != http.MethodGet {
			req.Header.Set("X-CSRF-Token", s.csrf)
		}
	}
	for _, opt := range opts {
		opt(req)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	result := rec.Result()
	defer result.Body.Close()
	raw, _ := io.ReadAll(result.Body)
	return e2eResp{method: method, path: path, status: result.StatusCode, header: result.Header, body: raw, cookies: result.Cookies()}
}

// e2eFailure is the error envelope of docs/http.md.
type e2eFailure struct {
	Error struct {
		Code    string `json:"code"`
		Details []struct {
			Field string `json:"field"`
			Code  string `json:"code"`
		} `json:"details"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

func (r e2eResp) failure(t *testing.T) e2eFailure {
	t.Helper()
	var f e2eFailure
	if err := json.Unmarshal(r.body, &f); err != nil || f.Error.Code == "" {
		t.Fatalf("%s %s: status %d has no error envelope", r.method, r.path, r.status)
	}
	return f
}

// want requires the status and returns the response. The failure message names
// the route and error code only, never a body that could hold a token.
func (r e2eResp) want(t *testing.T, status int) e2eResp {
	t.Helper()
	if r.status != status {
		code := ""
		var f e2eFailure
		if json.Unmarshal(r.body, &f) == nil {
			code = f.Error.Code
		}
		t.Fatalf("%s %s: status %d (error code %q), want %d", r.method, r.path, r.status, code, status)
	}
	return r
}

// wantError requires the status, the error code and, when field is not empty,
// exactly one detail with that field and code.
func (r e2eResp) wantError(t *testing.T, status int, code, field, fieldCode string) {
	t.Helper()
	r.want(t, status)
	f := r.failure(t)
	if f.Error.Code != code {
		t.Fatalf("%s %s: error code %q, want %q", r.method, r.path, f.Error.Code, code)
	}
	if f.RequestID == "" {
		t.Fatalf("%s %s: error response has no request_id", r.method, r.path)
	}
	if field == "" {
		return
	}
	if len(f.Error.Details) != 1 || f.Error.Details[0].Field != field || f.Error.Details[0].Code != fieldCode {
		t.Fatalf("%s %s: details %+v, want one {%s %s}", r.method, r.path, f.Error.Details, field, fieldCode)
	}
}

// data decodes the "data" member of a success envelope into v.
func (r e2eResp) data(t *testing.T, v any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(r.body, &envelope); err != nil || envelope.Data == nil {
		t.Fatalf("%s %s: no data envelope", r.method, r.path)
	}
	if err := json.Unmarshal(envelope.Data, v); err != nil {
		t.Fatalf("%s %s: unexpected data shape", r.method, r.path)
	}
}

// Response shapes used by the journeys.

type e2eCategory struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Slug     string  `json:"slug"`
	ParentID *string `json:"parent_id"`
	// SortOrder is the manual position among siblings.
	SortOrder int `json:"sort_order"`
}

type e2eNode struct {
	e2eCategory
	Children []e2eNode `json:"children"`
}

type e2eTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type e2eContent struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
}

type e2ePage[T any] struct {
	Items      []T `json:"items"`
	Pagination struct {
		Total int `json:"total"`
	} `json:"pagination"`
}

// Creation helpers. They require the success status of the route.

func (e *e2eEnv) createCategory(t *testing.T, s *e2eSession, name, slug string, parent *string) e2eCategory {
	t.Helper()
	body := map[string]any{"name": name, "slug": slug}
	if parent != nil {
		body["parent_id"] = *parent
	}
	var out e2eCategory
	e.do(s, http.MethodPost, "/categories", body).want(t, http.StatusCreated).data(t, &out)
	return out
}

func (e *e2eEnv) createTag(t *testing.T, s *e2eSession, name, slug string) e2eTag {
	t.Helper()
	var out e2eTag
	e.do(s, http.MethodPost, "/tags", map[string]string{"name": name, "slug": slug}).want(t, http.StatusCreated).data(t, &out)
	return out
}

func (e *e2eEnv) createContent(t *testing.T, s *e2eSession, slug string) e2eContent {
	t.Helper()
	var out e2eContent
	e.do(s, http.MethodPost, "/contents", map[string]string{"title": "Title " + slug, "slug": slug, "body": "body"}).want(t, http.StatusCreated).data(t, &out)
	return out
}

// link replaces the categories and tags of a content through the HTTP routes.
func (e *e2eEnv) link(t *testing.T, s *e2eSession, contentID string, categories []string, tags []string) {
	t.Helper()
	e.do(s, http.MethodPut, "/contents/"+contentID+"/categories", map[string][]string{"categories": nonNilIDs(categories)}).want(t, http.StatusOK)
	e.do(s, http.MethodPut, "/contents/"+contentID+"/tags", map[string][]string{"tags": nonNilIDs(tags)}).want(t, http.StatusOK)
}

func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// categoryIDsOf and tagIDsOf read the links of a content in response order.
func (e *e2eEnv) categoryIDsOf(t *testing.T, s *e2eSession, contentID string) []string {
	t.Helper()
	var out []e2eCategory
	e.do(s, http.MethodGet, "/contents/"+contentID+"/categories", nil).want(t, http.StatusOK).data(t, &out)
	ids := []string{}
	for _, c := range out {
		ids = append(ids, c.ID)
	}
	return ids
}

func (e *e2eEnv) tagIDsOf(t *testing.T, s *e2eSession, contentID string) []string {
	t.Helper()
	var out []e2eTag
	e.do(s, http.MethodGet, "/contents/"+contentID+"/tags", nil).want(t, http.StatusOK).data(t, &out)
	ids := []string{}
	for _, tag := range out {
		ids = append(ids, tag.ID)
	}
	return ids
}

// filteredContentIDs lists the ids of GET /contents?query, sorted.
func (e *e2eEnv) filteredContentIDs(t *testing.T, s *e2eSession, query string) []string {
	t.Helper()
	var page e2ePage[e2eContent]
	e.do(s, http.MethodGet, "/contents?"+query, nil).want(t, http.StatusOK).data(t, &page)
	ids := []string{}
	for _, c := range page.Items {
		ids = append(ids, c.ID)
	}
	if page.Pagination.Total != len(ids) {
		t.Fatalf("GET /contents?%s: total %d for %d items", query, page.Pagination.Total, len(ids))
	}
	slices.Sort(ids)
	return ids
}

func e2eSorted(ids ...string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}

// snapshot is the text of every row of the tables the taxonomy routes can
// change, so two snapshots are equal only when nothing changed, timestamps
// included.
func (e *e2eEnv) snapshot(t *testing.T) string {
	t.Helper()
	var out strings.Builder
	for _, table := range []string{"categories", "tags", "content_categories", "content_tags", "contents"} {
		var text string
		sql := `SELECT COALESCE(string_agg(x::text, '|' ORDER BY x::text), '') FROM ` + pgx.Identifier{table}.Sanitize() + ` x`
		if err := e.pool.QueryRow(e.ctx, sql).Scan(&text); err != nil {
			t.Fatalf("snapshot of %s failed", table)
		}
		out.WriteString(table + ":" + text + "\n")
	}
	return out.String()
}

// requireUnchanged runs fn and requires the snapshot to be the same afterwards.
func (e *e2eEnv) requireUnchanged(t *testing.T, label string, fn func()) {
	t.Helper()
	before := e.snapshot(t)
	fn()
	if after := e.snapshot(t); after != before {
		t.Fatalf("%s changed data", label)
	}
}

func (e *e2eEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	return n
}
