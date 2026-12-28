package app

import (
	"context"
	"encoding/json"
	"fmt"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	contentpg "golang-core/backend/internal/modules/content/postgres"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/modules/rbac/rbachttp"
)

// This file is the P08 acceptance test: the content lifecycle through the real
// router, real Auth/CSRF, the real AuthorizationService and PostgreSQL, reusing
// the harness of e2e_harness_integration_test.go. Journeys 1 to 7 and 9 are in
// TestIntegrationContentLifecycleAcceptance. Journey 8 (cancel-schedule over
// HTTP against a concurrent worker pass) is in
// TestIntegrationContentLifecycleCancelScheduleRacesWorker so that it can be
// repeated with -count. Users are created by the identity service, the catalog
// and system roles by the rbac bootstrap service, every other role by the
// management API. A past-due scheduled row is made with one direct UPDATE in the
// disposable test schema: it keeps the lifecycle CHECK consistent (status
// scheduled, scheduled_at in the past, published_at NULL).

// lcEnv is the harness environment with the router of cmd/api: the Admin
// content routes, the RBAC management routes and the public content routes.
type lcEnv struct {
	*e2eEnv
	repo *contentpg.Repository
}

func lcSetup(t *testing.T) *lcEnv {
	t.Helper()
	env := e2eSetup(t)
	repo := contentpg.New(env.pool)
	// Same wiring as cmd/api/main.go for the routes this test needs. Sessions
	// live in the database, so this router accepts the sessions of any login.
	auth := identityhttp.New(env.identity, e2eOrigin, false, nil)
	authz := rbac.NewAuthorizationService(env.rbacRepo)
	env.router = NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), env.pool, 2*time.Second, auth,
		contenthttp.New(content.NewService(repo), auth.Auth(), auth.CSRF(), authz),
		rbachttp.NewManagementHandler(management.NewService(env.rbacRepo), auth.Auth(), auth.CSRF(), authz),
		contenthttp.NewPublic(content.NewPublicService(repo)))
	return &lcEnv{e2eEnv: env, repo: repo}
}

// lcObject is the content object of the Admin API.
type lcObject struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Slug        string  `json:"slug"`
	Body        string  `json:"body"`
	Status      string  `json:"status"`
	ScheduledAt *string `json:"scheduled_at"`
	PublishedAt *string `json:"published_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// The exact key sets of the two content objects, sorted.
var (
	lcAdminFields  = []string{"body", "created_at", "id", "published_at", "scheduled_at", "slug", "status", "title", "updated_at"}
	lcPublicFields = []string{"body", "id", "published_at", "slug", "title"}
)

func lcSortedKeys(raw map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// lcTime parses an RFC 3339 timestamp and requires the UTC "Z" suffix.
func lcTime(t *testing.T, s string) time.Time {
	t.Helper()
	if !strings.HasSuffix(s, "Z") {
		t.Fatalf("timestamp %q is not in UTC", s)
	}
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("timestamp %q is not RFC 3339", s)
	}
	return v
}

// lcDecode requires the data of r to carry exactly the nine fields and decodes
// them.
func lcDecode(t *testing.T, r e2eResp) lcObject {
	t.Helper()
	var raw map[string]json.RawMessage
	r.data(t, &raw)
	if got := lcSortedKeys(raw); !slices.Equal(got, lcAdminFields) {
		t.Fatalf("%s %s: content object has fields %v, want exactly %v", r.method, r.path, got, lcAdminFields)
	}
	var o lcObject
	r.data(t, &o)
	return o
}

// require checks the status and that scheduled_at and published_at are set
// exactly when the status calls for it, with valid UTC timestamps.
func (o lcObject) require(t *testing.T, status string) {
	t.Helper()
	if o.Status != status {
		t.Fatalf("content %s has status %q, want %q", o.Slug, o.Status, status)
	}
	if (o.ScheduledAt != nil) != (status == "scheduled") || (o.PublishedAt != nil) != (status == "published") {
		t.Fatalf("content %s in status %q has the wrong scheduled_at/published_at: %v / %v", o.Slug, status, o.ScheduledAt != nil, o.PublishedAt != nil)
	}
	for _, ts := range []*string{o.ScheduledAt, o.PublishedAt} {
		if ts != nil {
			lcTime(t, *ts)
		}
	}
	lcTime(t, o.CreatedAt)
	lcTime(t, o.UpdatedAt)
}

func lcRawData(t *testing.T, r e2eResp) string {
	t.Helper()
	var raw json.RawMessage
	r.data(t, &raw)
	return string(raw)
}

// lcFuture is a time in the future, formatted as the schedule route expects.
func lcFuture(d time.Duration) string {
	return time.Now().Add(d).UTC().Truncate(time.Second).Format(time.RFC3339)
}

// lcRoute is one lifecycle route with the statuses it may start from and the
// status it leads to.
type lcRoute struct {
	name    string
	sources []string
	target  string
}

var lcTransitions = []lcRoute{
	{"publish", []string{"draft", "scheduled"}, "published"},
	{"schedule", []string{"draft", "scheduled"}, "scheduled"},
	{"cancel-schedule", []string{"scheduled"}, "draft"},
	{"unpublish", []string{"published"}, "draft"},
	{"archive", []string{"draft", "scheduled", "published"}, "archived"},
	{"restore", []string{"archived"}, "draft"},
}

var lcStatuses = []string{"draft", "scheduled", "published", "archived"}

// body is the request body that would make the route succeed: only schedule
// reads one.
func (r lcRoute) body() any {
	if r.name == "schedule" {
		return map[string]string{"scheduled_at": lcFuture(72 * time.Hour)}
	}
	return nil
}

// contentIn creates a content through the Admin API and moves it to status.
func (env *lcEnv) contentIn(t *testing.T, s *e2eSession, slug, status string) lcObject {
	t.Helper()
	r := env.do(s, http.MethodPost, "/contents", map[string]string{"title": "Title " + slug, "slug": slug, "body": "body of " + slug}).want(t, http.StatusCreated)
	created := lcDecode(t, r)
	created.require(t, "draft")
	var next e2eResp
	switch status {
	case "draft":
		return created
	case "scheduled":
		next = env.do(s, http.MethodPost, "/contents/"+created.ID+"/schedule", map[string]string{"scheduled_at": lcFuture(48 * time.Hour)})
	case "published":
		next = env.do(s, http.MethodPost, "/contents/"+created.ID+"/publish", nil)
	case "archived":
		next = env.do(s, http.MethodPost, "/contents/"+created.ID+"/archive", nil)
	default:
		t.Fatalf("unknown status %q", status)
	}
	o := lcDecode(t, next.want(t, http.StatusOK))
	o.require(t, status)
	return o
}

// fixtures creates, for each lifecycle route, a content in the first status
// that route accepts, so that a request the route denies would have changed it.
func (env *lcEnv) fixtures(t *testing.T, admin *e2eSession, prefix string) map[string]lcObject {
	t.Helper()
	out := map[string]lcObject{}
	for _, r := range lcTransitions {
		out[r.name] = env.contentIn(t, admin, prefix+"-"+r.name, r.sources[0])
	}
	return out
}

// get reads a content through GET /contents/:id.
func (env *lcEnv) get(t *testing.T, s *e2eSession, id string) lcObject {
	t.Helper()
	return lcDecode(t, env.do(s, http.MethodGet, "/contents/"+id, nil).want(t, http.StatusOK))
}

// makeDue sets scheduled_at of a scheduled content to the past by direct SQL in
// the disposable schema. status and published_at stay consistent with the CHECK.
func (env *lcEnv) makeDue(t *testing.T, id string) {
	t.Helper()
	tag, err := env.pool.Exec(env.ctx, `UPDATE contents SET scheduled_at = now() - interval '1 hour' WHERE id = $1 AND status = 'scheduled' AND published_at IS NULL`, id)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("cannot make content %s due", id)
	}
}

// Public API checks. They send no session.

func (env *lcEnv) publicSlugs(t *testing.T) []string {
	t.Helper()
	r := env.do(nil, http.MethodGet, "/public/contents?per_page=100", nil).want(t, http.StatusOK)
	requireHeaderNoStore(t, r)
	var page struct {
		Items      []map[string]json.RawMessage `json:"items"`
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}
	r.data(t, &page)
	if page.Pagination.Total > 100 {
		t.Fatalf("public list has %d entries, the helper reads one page of 100", page.Pagination.Total)
	}
	slugs := []string{}
	for _, item := range page.Items {
		if got := lcSortedKeys(item); !slices.Equal(got, lcPublicFields) {
			t.Fatalf("public list item has fields %v, want exactly %v", got, lcPublicFields)
		}
		var slug string
		if err := json.Unmarshal(item["slug"], &slug); err != nil {
			t.Fatal("public list item has no slug string")
		}
		slugs = append(slugs, slug)
	}
	return slugs
}

// lcErrorBody is the error object of a failure envelope without request_id.
func lcErrorBody(t *testing.T, r e2eResp) string {
	t.Helper()
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(r.body, &envelope); err != nil || envelope.Error == nil {
		t.Fatalf("%s %s: no error object", r.method, r.path)
	}
	return string(envelope.Error)
}

// requirePublic requires that o is served by the Public API, by slug and in the
// list, with exactly the five public fields and the values of the Admin object.
func (env *lcEnv) requirePublic(t *testing.T, o lcObject) {
	t.Helper()
	if o.Status != "published" || o.PublishedAt == nil {
		t.Fatalf("content %s is not published, so the Public API must not serve it", o.Slug)
	}
	r := env.do(nil, http.MethodGet, "/public/contents/"+o.Slug, nil).want(t, http.StatusOK)
	requireHeaderNoStore(t, r)
	var raw map[string]json.RawMessage
	r.data(t, &raw)
	if got := lcSortedKeys(raw); !slices.Equal(got, lcPublicFields) {
		t.Fatalf("public object has fields %v, want exactly %v", got, lcPublicFields)
	}
	var item struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Slug        string `json:"slug"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
	}
	r.data(t, &item)
	if item.ID != o.ID || item.Title != o.Title || item.Slug != o.Slug || item.Body != o.Body {
		t.Fatalf("public object of %s differs from the Admin object", o.Slug)
	}
	if !lcTime(t, item.PublishedAt).Equal(lcTime(t, *o.PublishedAt)) {
		t.Fatalf("public published_at of %s differs from the Admin object", o.Slug)
	}
	if !slices.Contains(env.publicSlugs(t), o.Slug) {
		t.Fatalf("public list lacks the published content %s", o.Slug)
	}
}

// requireHidden requires the same 404 for slug as for a slug that never
// existed, and that the list does not hold it.
func (env *lcEnv) requireHidden(t *testing.T, slug string) {
	t.Helper()
	miss := env.do(nil, http.MethodGet, "/public/contents/lc-no-such-slug", nil)
	miss.wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
	r := env.do(nil, http.MethodGet, "/public/contents/"+slug, nil)
	r.wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
	requireHeaderNoStore(t, r)
	if lcErrorBody(t, r) != lcErrorBody(t, miss) {
		t.Fatalf("the 404 for %s differs from the 404 of an unknown slug", slug)
	}
	if slices.Contains(env.publicSlugs(t), slug) {
		t.Fatalf("public list holds %s", slug)
	}
}

// requirePublicState applies requirePublic or requireHidden by the status of o.
func (env *lcEnv) requirePublicState(t *testing.T, o lcObject) {
	t.Helper()
	if o.Status == "published" {
		env.requirePublic(t, o)
		return
	}
	env.requireHidden(t, o.Slug)
}

// step sends one lifecycle request, requires 200, the nine fields, the target
// status and a newer updated_at, requires GET /contents/:id to return the same
// bytes and checks the Public API. before is the object before the request.
func (env *lcEnv) step(t *testing.T, s *e2eSession, before lcObject, route string, body any, status string) lcObject {
	t.Helper()
	r := env.do(s, http.MethodPost, "/contents/"+before.ID+"/"+route, body).want(t, http.StatusOK)
	requireHeaderNoStore(t, r)
	o := lcDecode(t, r)
	o.require(t, status)
	if o.ID != before.ID || o.Slug != before.Slug || o.CreatedAt != before.CreatedAt {
		t.Fatalf("%s changed id, slug or created_at of %s", route, before.Slug)
	}
	if !lcTime(t, o.UpdatedAt).After(lcTime(t, before.UpdatedAt)) {
		t.Fatalf("%s did not move updated_at of %s", route, before.Slug)
	}
	if lcRawData(t, env.do(s, http.MethodGet, "/contents/"+before.ID, nil).want(t, http.StatusOK)) != lcRawData(t, r) {
		t.Fatalf("GET after %s differs from the response of %s", route, route)
	}
	env.requirePublicState(t, o)
	return o
}

// lcRolesOf lists the roles by name.
func (env *lcEnv) lcRolesOf(t *testing.T, admin *e2eSession) map[string]e2eRole {
	t.Helper()
	var roles []e2eRole
	env.do(admin, http.MethodGet, "/roles", nil).want(t, http.StatusOK).data(t, &roles)
	out := map[string]e2eRole{}
	for _, r := range roles {
		out[r.Name] = r
	}
	return out
}

func TestIntegrationContentLifecycleAcceptance(t *testing.T) {
	env := lcSetup(t)

	adminUser := env.newUser(t, "lc-admin@example.test")
	editorUser := env.newUser(t, "lc-editor@example.test")
	viewerUser := env.newUser(t, "lc-viewer@example.test")
	updaterUser := env.newUser(t, "lc-updater@example.test")
	noRoleUser := env.newUser(t, "lc-norole@example.test")

	// The product bootstrap seeds the 20-permission catalog and the system roles
	// and grants admin to the first user. Every other assignment, and the custom
	// role that holds content.update only, go through the management API.
	env.bootstrapAdmin(t, adminUser.email)
	admin := env.login(t, adminUser)
	roles := env.lcRolesOf(t, admin)
	for _, name := range []string{rbactest.Admin, rbactest.Editor, rbactest.Viewer} {
		if !roles[name].IsSystem {
			t.Fatalf("system role %s missing", name)
		}
	}
	assign := func(u e2eUser, roleID string) {
		t.Helper()
		env.do(admin, http.MethodPut, "/users/"+u.id+"/roles", map[string][]string{"roles": {roleID}}).want(t, http.StatusOK)
	}
	var updaterRole e2eRole
	env.do(admin, http.MethodPost, "/roles", map[string]string{"name": "lc content updater", "description": "e2e"}).want(t, http.StatusCreated).data(t, &updaterRole)
	env.do(admin, http.MethodPut, "/roles/"+updaterRole.ID+"/permissions", map[string][]string{"permissions": {string(rbac.ContentUpdate)}}).want(t, http.StatusOK).data(t, &updaterRole)
	if !slices.Equal(updaterRole.Permissions, []string{string(rbac.ContentUpdate)}) {
		t.Fatal("the custom role must hold content.update and nothing else")
	}
	assign(editorUser, roles[rbactest.Editor].ID)
	assign(viewerUser, roles[rbactest.Viewer].ID)
	assign(updaterUser, updaterRole.ID)
	editor := env.login(t, editorUser)
	viewer := env.login(t, viewerUser)
	updater := env.login(t, updaterUser)
	noRole := env.login(t, noRoleUser)

	t.Run("journey1 not logged in", func(t *testing.T) {
		fx := env.fixtures(t, admin, "j1")
		env.requireUnchanged(t, "requests without a session", func() {
			for _, r := range lcTransitions {
				path := "/contents/" + fx[r.name].ID + "/" + r.name
				t.Run(r.name, func(t *testing.T) {
					env.do(nil, http.MethodPost, path, r.body()).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
					env.do(nil, http.MethodPost, path, r.body(), e2eCookieValue("not-a-session")).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
					// Authentication comes before id validation.
					env.do(nil, http.MethodPost, "/contents/not-a-uuid/"+r.name, r.body()).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
				})
			}
		})
		// The two public routes need no session, with or without a cookie.
		published := fx["unpublish"]
		for _, opt := range [][]e2eOption{nil, {e2eCookieValue("not-a-session")}} {
			list := env.do(nil, http.MethodGet, "/public/contents", nil, opt...).want(t, http.StatusOK)
			requireHeaderNoStore(t, list)
			detail := env.do(nil, http.MethodGet, "/public/contents/"+published.Slug, nil, opt...).want(t, http.StatusOK)
			requireHeaderNoStore(t, detail)
		}
		env.requirePublic(t, published)
	})

	t.Run("journey2 editor runs the full lifecycle", func(t *testing.T) {
		r := env.do(editor, http.MethodPost, "/contents", map[string]string{"title": "Lifecycle flow", "slug": "lc-flow", "body": "flow body"}).want(t, http.StatusCreated)
		o := lcDecode(t, r)
		o.require(t, "draft")
		env.requirePublicState(t, o)

		o = env.step(t, editor, o, "publish", nil, "published")
		if lcTime(t, *o.PublishedAt).Before(time.Now().Add(-time.Minute)) {
			t.Fatal("published_at is not the time of the publish request")
		}
		o = env.step(t, editor, o, "unpublish", nil, "draft")

		first := time.Now().Add(2 * time.Hour).In(time.FixedZone("UTC+7", 7*3600)).Truncate(time.Second)
		o = env.step(t, editor, o, "schedule", map[string]string{"scheduled_at": first.Format(time.RFC3339)}, "scheduled")
		if !lcTime(t, *o.ScheduledAt).Equal(first) {
			t.Fatal("schedule did not store the requested time")
		}
		second := first.Add(time.Hour)
		o = env.step(t, editor, o, "schedule", map[string]string{"scheduled_at": second.Format(time.RFC3339)}, "scheduled")
		if !lcTime(t, *o.ScheduledAt).Equal(second) {
			t.Fatal("rescheduling did not store the new time")
		}
		o = env.step(t, editor, o, "cancel-schedule", nil, "draft")
		o = env.step(t, editor, o, "archive", nil, "archived")
		o = env.step(t, editor, o, "restore", nil, "draft")

		// The other paths of the table: scheduled to published, published to
		// archived, back to draft.
		o = env.step(t, editor, o, "schedule", map[string]string{"scheduled_at": lcFuture(3 * time.Hour)}, "scheduled")
		o = env.step(t, editor, o, "publish", nil, "published")
		o = env.step(t, editor, o, "archive", nil, "archived")
		env.step(t, editor, o, "restore", nil, "draft")
	})

	t.Run("journey3 every route and every source status", func(t *testing.T) {
		// Allowed sources: 200, nine fields, target status, Public API state.
		for _, r := range lcTransitions {
			for _, source := range r.sources {
				t.Run(r.name+" from "+source, func(t *testing.T) {
					c := env.contentIn(t, admin, "j3-"+r.name+"-from-"+source, source)
					env.step(t, admin, c, r.name, r.body(), r.target)
				})
			}
		}
		// Every other source: 409 CONFLICT without details, the row unchanged.
		for _, r := range lcTransitions {
			for _, source := range lcStatuses {
				if slices.Contains(r.sources, source) {
					continue
				}
				t.Run(r.name+" on "+source+" is a conflict", func(t *testing.T) {
					c := env.contentIn(t, admin, "j3-"+r.name+"-on-"+source, source)
					env.requireUnchanged(t, r.name+" on "+source, func() {
						resp := env.do(admin, http.MethodPost, "/contents/"+c.ID+"/"+r.name, r.body())
						resp.wantError(t, http.StatusConflict, "CONFLICT", "", "")
						requireHeaderNoStore(t, resp)
						if len(resp.failure(t).Error.Details) != 0 {
							t.Fatal("409 must not carry details")
						}
					})
					if got := env.get(t, admin, c.ID); lcRawJSON(t, got) != lcRawJSON(t, c) {
						t.Fatal("the content changed")
					}
					env.requirePublicState(t, c)
				})
			}
		}

		t.Run("soft-deleted content is 404 on every route", func(t *testing.T) {
			// A deleted draft would be a valid source of publish, schedule and
			// archive, and a deleted published entry one of unpublish and
			// archive: 404 must win over both the 200 and the 409.
			draft := env.contentIn(t, admin, "j3-deleted-draft", "draft")
			published := env.contentIn(t, admin, "j3-deleted-published", "published")
			archived := env.contentIn(t, admin, "j3-deleted-archived", "archived")
			for _, c := range []lcObject{draft, published, archived} {
				env.do(admin, http.MethodDelete, "/contents/"+c.ID, nil).want(t, http.StatusNoContent)
				env.requireHidden(t, c.Slug)
			}
			env.requireUnchanged(t, "transitions on deleted content", func() {
				for _, r := range lcTransitions {
					for _, c := range []lcObject{draft, published, archived} {
						resp := env.do(admin, http.MethodPost, "/contents/"+c.ID+"/"+r.name, r.body())
						resp.wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
						requireHeaderNoStore(t, resp)
					}
					env.do(admin, http.MethodPost, "/contents/"+e2eUnknownID+"/"+r.name, r.body()).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
				}
			})
		})

		t.Run("malformed id is a 400 on every route", func(t *testing.T) {
			env.requireUnchanged(t, "malformed ids", func() {
				for _, r := range lcTransitions {
					env.do(admin, http.MethodPost, "/contents/not-a-uuid/"+r.name, r.body()).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "id", "uuid")
				}
			})
		})

		t.Run("schedule body errors", func(t *testing.T) {
			c := env.contentIn(t, admin, "j3-schedule-body", "draft")
			path := "/contents/" + c.ID + "/schedule"
			past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
			cases := []struct {
				name  string
				body  any
				field string
				code  string
			}{
				{"time in the past", map[string]string{"scheduled_at": past}, "scheduled_at", "min"},
				{"missing key", map[string]string{}, "scheduled_at", "required"},
				{"null", `{"scheduled_at":null}`, "scheduled_at", "required"},
				{"not a string", `{"scheduled_at":5}`, "scheduled_at", "type"},
				{"not RFC 3339", map[string]string{"scheduled_at": "tomorrow"}, "scheduled_at", "format"},
				{"no zone", map[string]string{"scheduled_at": "2099-01-01T09:00:00"}, "scheduled_at", "format"},
				{"broken JSON", "{", "", ""},
			}
			env.requireUnchanged(t, "invalid schedule bodies", func() {
				for _, tc := range cases {
					env.do(admin, http.MethodPost, path, tc.body).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", tc.field, tc.code)
				}
			})
		})

		t.Run("status filter takes the four statuses", func(t *testing.T) {
			for _, status := range lcStatuses {
				var page struct {
					Items      []map[string]json.RawMessage `json:"items"`
					Pagination struct {
						Total int `json:"total"`
					} `json:"pagination"`
				}
				env.do(admin, http.MethodGet, "/contents?per_page=100&status="+status, nil).want(t, http.StatusOK).data(t, &page)
				if want := env.count(t, `SELECT count(*) FROM contents WHERE status = $1 AND deleted_at IS NULL`, status); page.Pagination.Total != want || want == 0 || want > 100 {
					t.Fatalf("status=%s lists %d entries, the database has %d live rows", status, page.Pagination.Total, want)
				}
				for _, item := range page.Items {
					if got := lcSortedKeys(item); !slices.Equal(got, lcAdminFields) {
						t.Fatalf("list item has fields %v, want exactly %v", got, lcAdminFields)
					}
					var got string
					if err := json.Unmarshal(item["status"], &got); err != nil || got != status {
						t.Fatalf("status=%s returned an entry in status %q", status, got)
					}
				}
			}
			env.do(admin, http.MethodGet, "/contents?status=bogus", nil).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "status", "oneof")
		})
	})

	t.Run("journey4 K1: POST creates drafts, PATCH never changes the status", func(t *testing.T) {
		for _, status := range []string{"published", "scheduled", "archived", "bogus"} {
			slug := "j4-post-" + status
			env.requireUnchanged(t, "POST with status "+status, func() {
				env.do(editor, http.MethodPost, "/contents", map[string]string{"title": "Title", "slug": slug, "body": "b", "status": status}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "status", "oneof")
			})
			if env.count(t, `SELECT count(*) FROM contents WHERE slug = $1`, slug) != 0 {
				t.Fatalf("POST with status %s created a row", status)
			}
		}
		for i, status := range []string{"draft", ""} {
			r := env.do(editor, http.MethodPost, "/contents", map[string]string{"title": "Title", "slug": fmt.Sprintf("j4-post-draft-%d", i), "status": status}).want(t, http.StatusCreated)
			lcDecode(t, r).require(t, "draft")
		}

		draft := env.contentIn(t, admin, "j4-patch-draft", "draft")
		for _, status := range []string{"published", "scheduled", "archived", "bogus", ""} {
			env.requireUnchanged(t, "PATCH of status "+status, func() {
				// The title is valid: a rejected status must not apply it either.
				env.do(editor, http.MethodPatch, "/contents/"+draft.ID, map[string]string{"title": "Not applied", "status": status}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "status", "oneof")
			})
		}
		env.requirePublicState(t, draft)

		published := env.contentIn(t, admin, "j4-patch-published", "published")
		env.requireUnchanged(t, "PATCH status draft on a published content", func() {
			env.do(editor, http.MethodPatch, "/contents/"+published.ID, map[string]string{"status": "draft"}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "status", "oneof")
		})
		env.requirePublic(t, published)

		// PATCH of the title keeps the status and published_at, and the new
		// title shows on the Public API at once.
		r := env.do(editor, http.MethodPatch, "/contents/"+published.ID, map[string]string{"title": "Title after the patch"}).want(t, http.StatusOK)
		patched := lcDecode(t, r)
		patched.require(t, "published")
		if patched.Title != "Title after the patch" || *patched.PublishedAt != *published.PublishedAt || !lcTime(t, patched.UpdatedAt).After(lcTime(t, published.UpdatedAt)) {
			t.Fatal("PATCH of the title did not keep published_at or move updated_at")
		}
		env.requirePublic(t, patched)
		pub := env.do(nil, http.MethodGet, "/public/contents/"+patched.Slug, nil).want(t, http.StatusOK)
		var item struct {
			Title string `json:"title"`
		}
		pub.data(t, &item)
		if item.Title != "Title after the patch" {
			t.Fatal("the Public API does not show the new title")
		}

		// A status equal to the current one is accepted and the other fields
		// are applied.
		r = env.do(editor, http.MethodPatch, "/contents/"+published.ID, map[string]string{"status": "published", "body": "body after the patch"}).want(t, http.StatusOK)
		again := lcDecode(t, r)
		again.require(t, "published")
		if again.Body != "body after the patch" || *again.PublishedAt != *published.PublishedAt {
			t.Fatal("PATCH with the current status did not apply the body or kept published_at")
		}
		env.requirePublic(t, again)

		// A scheduled content keeps its time and stays hidden.
		scheduled := env.contentIn(t, admin, "j4-patch-scheduled", "scheduled")
		r = env.do(editor, http.MethodPatch, "/contents/"+scheduled.ID, map[string]string{"title": "Scheduled, new title"}).want(t, http.StatusOK)
		sch := lcDecode(t, r)
		sch.require(t, "scheduled")
		if *sch.ScheduledAt != *scheduled.ScheduledAt {
			t.Fatal("PATCH changed scheduled_at")
		}
		env.requireHidden(t, sch.Slug)
	})

	t.Run("journey5 authorization", func(t *testing.T) {
		fx := env.fixtures(t, admin, "j5")
		denied := func(t *testing.T, who string, s *e2eSession) {
			t.Helper()
			env.requireUnchanged(t, "requests of "+who, func() {
				for _, r := range lcTransitions {
					resp := env.do(s, http.MethodPost, "/contents/"+fx[r.name].ID+"/"+r.name, r.body())
					resp.wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
					requireHeaderNoStore(t, resp)
				}
			})
		}
		t.Run("viewer reads and gets 403 on all six routes", func(t *testing.T) {
			env.get(t, viewer, fx["publish"].ID)
			denied(t, "viewer", viewer)
			env.requirePublic(t, fx["unpublish"])
		})
		t.Run("a role with only content.update patches the title and gets 403 on transitions", func(t *testing.T) {
			c := env.contentIn(t, admin, "j5-updater", "draft")
			r := env.do(updater, http.MethodPatch, "/contents/"+c.ID, map[string]string{"title": "Updated by the updater"}).want(t, http.StatusOK)
			o := lcDecode(t, r)
			o.require(t, "draft")
			if o.Title != "Updated by the updater" || env.get(t, admin, c.ID).Title != o.Title {
				t.Fatal("the content.update role did not change the title")
			}
			denied(t, "content.update role", updater)
			env.requireUnchanged(t, "content.update role on its own content", func() {
				for _, r := range lcTransitions {
					env.do(updater, http.MethodPost, "/contents/"+c.ID+"/"+r.name, r.body()).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
				}
			})
		})
		t.Run("a user without roles gets 403 even for a malformed or unknown id", func(t *testing.T) {
			denied(t, "user without roles", noRole)
			env.requireUnchanged(t, "user without roles with bad ids", func() {
				for _, r := range lcTransitions {
					for _, id := range []string{"not-a-uuid", "12345", e2eUnknownID} {
						env.do(noRole, http.MethodPost, "/contents/"+id+"/"+r.name, r.body()).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
					}
				}
				// A broken body is not read before the permission is checked.
				env.do(noRole, http.MethodPost, "/contents/"+fx["schedule"].ID+"/schedule", "{").wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
			})
		})
		t.Run("the same malformed id is a 400 for a user that holds the permission", func(t *testing.T) {
			for _, r := range lcTransitions {
				env.do(editor, http.MethodPost, "/contents/not-a-uuid/"+r.name, r.body()).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "id", "uuid")
				env.do(editor, http.MethodPost, "/contents/"+e2eUnknownID+"/"+r.name, r.body()).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
			}
		})
	})

	t.Run("journey6 CSRF and Origin", func(t *testing.T) {
		fx := env.fixtures(t, admin, "j6")
		variants := []struct {
			name string
			opts []e2eOption
		}{
			{"missing token", []e2eOption{e2eNoCSRF()}},
			{"wrong token", []e2eOption{e2eCSRF(strings.Repeat("A", 43))}},
			{"short token", []e2eOption{e2eCSRF("x")}},
			{"foreign origin", []e2eOption{e2eOriginIs("https://evil.example")}},
			{"origin null", []e2eOption{e2eOriginIs("null")}},
			{"no origin and no referer", []e2eOption{e2eNoOrigin()}},
			{"no origin and foreign referer", []e2eOption{e2eNoOrigin(), e2eRefererIs("https://evil.example/page")}},
		}
		// editor holds content.publish, so only the CSRF or Origin check can
		// refuse these requests. Each fixture is in a valid source status.
		for _, r := range lcTransitions {
			for _, v := range variants {
				t.Run(r.name+"/"+v.name, func(t *testing.T) {
					env.requireUnchanged(t, r.name+" with "+v.name, func() {
						resp := env.do(editor, http.MethodPost, "/contents/"+fx[r.name].ID+"/"+r.name, r.body(), v.opts...)
						resp.wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
						requireHeaderNoStore(t, resp)
					})
				})
			}
		}
		env.requirePublic(t, fx["unpublish"])
	})

	t.Run("journey7 worker publishes due content", func(t *testing.T) {
		started := time.Now()
		due1 := env.contentIn(t, admin, "j7-due-1", "scheduled")
		due2 := env.contentIn(t, admin, "j7-due-2", "scheduled")
		future := env.contentIn(t, admin, "j7-future", "scheduled")
		draft := env.contentIn(t, admin, "j7-draft", "draft")
		deleted := env.contentIn(t, admin, "j7-due-deleted", "scheduled")
		env.makeDue(t, due1.ID)
		env.makeDue(t, due2.ID)
		env.makeDue(t, deleted.ID)
		env.do(admin, http.MethodDelete, "/contents/"+deleted.ID, nil).want(t, http.StatusNoContent)

		// A due row is still hidden before the worker runs: visibility follows
		// the status, never scheduled_at.
		for _, c := range []lcObject{due1, due2, future, draft, deleted} {
			env.requireHidden(t, c.Slug)
		}
		before := env.get(t, admin, due1.ID)
		before.require(t, "scheduled")
		if !lcTime(t, *before.ScheduledAt).Before(time.Now()) {
			t.Fatal("the fixture is not due")
		}
		futureBefore := lcRawJSON(t, env.get(t, admin, future.ID))

		// One pass of the worker: the repository call the loop makes for each
		// batch of at most 50 rows.
		n, err := env.repo.PublishDue(env.ctx, 50)
		if err != nil || n != 2 {
			t.Fatalf("PublishDue published %d rows (error %v), want 2", n, err)
		}
		for _, c := range []lcObject{due1, due2} {
			o := env.get(t, admin, c.ID)
			o.require(t, "published")
			if p := lcTime(t, *o.PublishedAt); p.Before(started.Add(-time.Minute)) || p.After(time.Now().Add(time.Minute)) {
				t.Fatal("published_at is not the time of the worker pass")
			}
			if !lcTime(t, o.UpdatedAt).After(lcTime(t, c.UpdatedAt)) {
				t.Fatal("the worker did not move updated_at")
			}
			env.requirePublic(t, o)
		}
		// Not due, not scheduled and soft-deleted content is untouched.
		if lcRawJSON(t, env.get(t, admin, future.ID)) != futureBefore {
			t.Fatal("the worker changed a content scheduled in the future")
		}
		env.requireHidden(t, future.Slug)
		env.requireHidden(t, draft.Slug)
		env.requireHidden(t, deleted.Slug)
		var status string
		var deletedAt *time.Time
		if err := env.pool.QueryRow(env.ctx, `SELECT status, deleted_at FROM contents WHERE id = $1`, deleted.ID).Scan(&status, &deletedAt); err != nil || status != "scheduled" || deletedAt == nil {
			t.Fatal("the worker changed a soft-deleted row")
		}
		env.do(admin, http.MethodGet, "/contents/"+deleted.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
		// A second pass finds nothing.
		if n, err := env.repo.PublishDue(env.ctx, 50); err != nil || n != 0 {
			t.Fatalf("second PublishDue published %d rows (error %v), want 0", n, err)
		}

		// The real worker loop: its first pass starts at once on Start, so no
		// waiting for the 30 second interval. The interval here is an hour.
		due3 := env.contentIn(t, admin, "j7-due-3", "scheduled")
		env.makeDue(t, due3.ID)
		worker := content.NewScheduledPublisher(env.repo, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
		worker.Start()
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = worker.Shutdown(ctx)
		})
		deadline := time.Now().Add(20 * time.Second)
		for env.count(t, `SELECT count(*) FROM contents WHERE id = $1 AND status = 'published'`, due3.ID) == 0 {
			if time.Now().After(deadline) {
				t.Fatal("the worker did not publish the due content in time")
			}
			time.Sleep(50 * time.Millisecond)
		}
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := worker.Shutdown(stop); err != nil {
			t.Fatal("the worker did not stop within the limit")
		}
		o := env.get(t, admin, due3.ID)
		o.require(t, "published")
		env.requirePublic(t, o)
		if lcRawJSON(t, env.get(t, admin, future.ID)) != futureBefore {
			t.Fatal("the worker loop changed a content scheduled in the future")
		}
		env.requireHidden(t, future.Slug)
	})

	t.Run("journey9 Public API", func(t *testing.T) {
		// Newest first by published_at, then id.
		var order []lcObject
		for i := 1; i <= 3; i++ {
			order = append(order, env.contentIn(t, admin, fmt.Sprintf("j9-order-%d", i), "published"))
		}
		var got []string
		for _, slug := range env.publicSlugs(t) {
			if strings.HasPrefix(slug, "j9-order-") {
				got = append(got, slug)
			}
		}
		if !slices.Equal(got, []string{"j9-order-3", "j9-order-2", "j9-order-1"}) {
			t.Fatalf("public list order of the three entries = %v", got)
		}
		for _, o := range order {
			env.requirePublic(t, o)
		}

		// draft, scheduled (even past due), archived, soft-deleted and unknown
		// slugs give one and the same 404.
		draft := env.contentIn(t, admin, "j9-draft", "draft")
		scheduled := env.contentIn(t, admin, "j9-scheduled", "scheduled")
		env.makeDue(t, scheduled.ID)
		archived := env.contentIn(t, admin, "j9-archived", "archived")
		gone := env.contentIn(t, admin, "j9-gone", "published")
		env.requirePublic(t, gone)
		env.do(admin, http.MethodDelete, "/contents/"+gone.ID, nil).want(t, http.StatusNoContent)
		for _, slug := range []string{draft.Slug, scheduled.Slug, archived.Slug, gone.Slug, "j9-unknown", "Bad_Slug", "a%2Fb", strings.Repeat("a", 256)} {
			env.requireHidden(t, slug)
		}

		// Archiving is not deleting: the Admin API still reads and restores the
		// entry. A soft-deleted entry is gone for the Admin API and keeps its slug.
		env.get(t, admin, archived.ID).require(t, "archived")
		env.step(t, admin, archived, "restore", nil, "draft")
		env.do(admin, http.MethodGet, "/contents/"+gone.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
		env.do(admin, http.MethodPost, "/contents", map[string]string{"title": "Again", "slug": gone.Slug}).wantError(t, http.StatusConflict, "CONFLICT", "", "")

		// Unpublish and archive take effect on the next request.
		o := order[0]
		o = env.step(t, admin, o, "unpublish", nil, "draft")
		env.requireHidden(t, o.Slug)
		o = env.step(t, admin, o, "publish", nil, "published")
		env.requirePublic(t, o)
		env.step(t, admin, o, "archive", nil, "archived")

		// Paging and the methods other than GET.
		var page struct {
			Items      []json.RawMessage `json:"items"`
			Pagination struct {
				Page       int `json:"page"`
				PerPage    int `json:"per_page"`
				Total      int `json:"total"`
				TotalPages int `json:"total_pages"`
			} `json:"pagination"`
		}
		r := env.do(nil, http.MethodGet, "/public/contents?per_page=1&page=2", nil).want(t, http.StatusOK)
		r.data(t, &page)
		if len(page.Items) != 1 || page.Pagination.Page != 2 || page.Pagination.PerPage != 1 || page.Pagination.TotalPages != page.Pagination.Total {
			t.Fatalf("pagination = %+v", page.Pagination)
		}
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			resp := env.do(admin, method, "/public/contents", nil)
			resp.wantError(t, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "", "")
			requireHeaderNoStore(t, resp)
		}
	})
}

// lcRawJSON is the Admin object of o as the bytes the API would send.
func lcRawJSON(t *testing.T, o lcObject) string {
	t.Helper()
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal("cannot encode the content object")
	}
	return string(raw)
}

// TestIntegrationContentLifecycleCancelScheduleRacesWorker is journey 8: the
// cancel-schedule route over HTTP and one worker pass (PublishDue, the call the
// worker loop makes) race for a due scheduled content. Exactly one wins: either
// the worker publishes and the route answers 409, or the route returns the
// content to draft and the worker publishes nothing. The CHECK of the table
// forbids mixed states, and a violation would surface as a 500 or a worker
// error, both of which fail the test.
func TestIntegrationContentLifecycleCancelScheduleRacesWorker(t *testing.T) {
	env := lcSetup(t)
	adminUser := env.newUser(t, "lc-race-admin@example.test")
	env.bootstrapAdmin(t, adminUser.email)
	admin := env.login(t, adminUser)

	// Open the connections up front so the two requests are not staggered by
	// connection setup.
	conns := make([]interface{ Release() }, 0, 4)
	for range 4 {
		conn, err := env.pool.Acquire(env.ctx)
		if err != nil {
			t.Fatal("cannot warm the pool")
		}
		conns = append(conns, conn)
	}
	for _, c := range conns {
		c.Release()
	}

	const rounds = 10
	workerWon, requestWon := 0, 0
	for i := range rounds {
		c := env.contentIn(t, admin, fmt.Sprintf("race-%d", i), "scheduled")
		env.makeDue(t, c.ID)
		env.requireHidden(t, c.Slug)

		var published int
		var passErr error
		results := e2eRunTogether(
			func() e2eResp { return env.do(admin, http.MethodPost, "/contents/"+c.ID+"/cancel-schedule", nil) },
			func() e2eResp {
				published, passErr = env.repo.PublishDue(env.ctx, 50)
				return e2eResp{}
			},
		)
		if passErr != nil {
			t.Fatalf("round %d: the worker pass failed: %v", i, passErr)
		}
		request := results[0]
		final := env.get(t, admin, c.ID)
		switch {
		case published == 1:
			// The worker won: the transition finds a published row.
			request.wantError(t, http.StatusConflict, "CONFLICT", "", "")
			final.require(t, "published")
			env.requirePublic(t, final)
			workerWon++
		case published == 0:
			// The transition won: draft, no schedule, no publish time, not public.
			request.want(t, http.StatusOK)
			if lcRawData(t, request) != lcRawData(t, env.do(admin, http.MethodGet, "/contents/"+c.ID, nil).want(t, http.StatusOK)) {
				t.Fatalf("round %d: the response of cancel-schedule differs from the stored row", i)
			}
			final.require(t, "draft")
			env.requireHidden(t, c.Slug)
			requestWon++
		default:
			t.Fatalf("round %d: the worker published %d rows, want 0 or 1", i, published)
		}
	}
	if left := env.count(t, `SELECT count(*) FROM contents WHERE slug LIKE 'race-%' AND status = 'scheduled'`); left != 0 {
		t.Fatalf("%d racing rows are still scheduled", left)
	}
	if got := env.count(t, `SELECT count(*) FROM contents WHERE slug LIKE 'race-%' AND status IN ('draft', 'published')`); got != rounds {
		t.Fatalf("%d racing rows ended draft or published, want %d", got, rounds)
	}
	t.Logf("worker won %d rounds, cancel-schedule won %d", workerWon, requestWon)
}
