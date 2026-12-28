package app

import (
	"encoding/json"
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/rbac"
)

const publishEntryID = "00000000-0000-4000-8000-000000000001"

// publishRoute is one lifecycle route and the statuses it accepts.
type publishRoute struct {
	name    string
	sources []content.Status
	to      content.Status
}

// publishRoutes is the transition table of P08.1 written out independently of
// content.Transition.
var publishRoutes = []publishRoute{
	{"publish", []content.Status{content.StatusDraft, content.StatusScheduled}, content.StatusPublished},
	{"schedule", []content.Status{content.StatusDraft, content.StatusScheduled}, content.StatusScheduled},
	{"cancel-schedule", []content.Status{content.StatusScheduled}, content.StatusDraft},
	{"unpublish", []content.Status{content.StatusPublished}, content.StatusDraft},
	{"archive", []content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished}, content.StatusArchived},
	{"restore", []content.Status{content.StatusArchived}, content.StatusDraft},
}

var publishStatuses = []content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished, content.StatusArchived}

func (r publishRoute) path(id string) string { return "/api/v1/contents/" + id + "/" + r.name }

func (r publishRoute) body() string {
	if r.name == "schedule" {
		return `{"scheduled_at":"` + time.Now().UTC().Add(48*time.Hour).Format(time.RFC3339) + `"}`
	}
	return ""
}

// publishSession is a logged-in fixture holding one entry in a given status.
type publishSession struct {
	authTestFixture
	cookie *http.Cookie
	token  string
}

func newPublishSession(t *testing.T, status content.Status, roles ...authTestRole) publishSession {
	t.Helper()
	f := newAuthTestFixture(t, roles...)
	cookie, token := f.login(t)
	entry := content.Content{
		ID: publishEntryID, Title: "Hello", Slug: "hello", Body: "World", Status: status,
		CreatedAt: time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 11, 15, 5, 0, 0, 0, time.UTC),
	}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	switch status {
	case content.StatusScheduled:
		entry.ScheduledAt = &at
	case content.StatusPublished:
		entry.PublishedAt = &at
	}
	f.repo.items = append(f.repo.items, entry)
	return publishSession{authTestFixture: f, cookie: cookie, token: token}
}

func (s publishSession) call(r publishRoute, id string) *httptest.ResponseRecorder {
	return s.do(http.MethodPost, r.path(id), r.body(), s.cookie,
		map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": s.token, "Content-Type": "application/json"})
}

// requireRowUnchanged checks that nothing reached the repository and the
// stored row equals before.
func (s publishSession) requireRowUnchanged(t *testing.T, before content.Content) {
	t.Helper()
	if s.repo.transitions != 0 || s.repo.writes != 0 || !reflect.DeepEqual(s.repo.items[0], before) {
		t.Fatalf("row changed or reached the repository: transitions=%d writes=%d row=%+v want=%+v", s.repo.transitions, s.repo.writes, s.repo.items[0], before)
	}
}

func requireErrorEnvelope(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	requireAuthTestError(t, response, status, code)
	requireAuthTestNoStore(t, response)
	var body struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.RequestID == "" {
		t.Fatalf("error without request_id: %s", response.Body.String())
	}
}

func requireNineKeys(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var d map[string]any
	decodeAuthTestData(t, response, &d)
	var keys []string
	for k := range d {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"body", "created_at", "id", "published_at", "scheduled_at", "slug", "status", "title", "updated_at"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	return d
}

// TestPublishRoutesAllowedForAdminAndEditor: the system roles admin and editor
// (from rbac.SystemRoles) run every route from each valid source and get 409
// from each invalid one, which leaves the row unchanged.
func TestPublishRoutesAllowedForAdminAndEditor(t *testing.T) {
	for _, roleName := range []string{rbactest.Admin, rbactest.Editor} {
		for _, r := range publishRoutes {
			for _, from := range publishStatuses {
				t.Run(roleName+" "+r.name+" from "+string(from), func(t *testing.T) {
					s := newPublishSession(t, from, authTestSystemRole(t, roleName))
					before := s.repo.items[0]
					response := s.call(r, publishEntryID)
					if !slices.Contains(r.sources, from) {
						requireErrorEnvelope(t, response, http.StatusConflict, "CONFLICT")
						if !reflect.DeepEqual(s.repo.items[0], before) {
							t.Fatal("409 changed the row")
						}
						return
					}
					requireAuthTestStatus(t, response, http.StatusOK)
					requireAuthTestNoStore(t, response)
					d := requireNineKeys(t, response)
					if d["status"] != string(r.to) {
						t.Fatalf("status = %v, want %s", d["status"], r.to)
					}
					if (d["scheduled_at"] != nil) != (r.to == content.StatusScheduled) || (d["published_at"] != nil) != (r.to == content.StatusPublished) {
						t.Fatalf("lifecycle fields = %v / %v for %s", d["scheduled_at"], d["published_at"], r.to)
					}
				})
			}
		}
	}
}

func TestPublishRoutesForbiddenForViewer(t *testing.T) {
	for _, r := range publishRoutes {
		t.Run(r.name, func(t *testing.T) {
			s := newPublishSession(t, r.sources[0], authTestSystemRole(t, rbactest.Viewer))
			before := s.repo.items[0]
			requireForbidden(t, s.call(r, publishEntryID))
			s.requireRowUnchanged(t, before)
		})
	}
}

// TestPublishRoutesUserWithoutRoles: 403 for every route, also for a malformed
// and an unknown id, because authorization runs before ID validation. The same
// ids give 400 and 404 for an admin.
func TestPublishRoutesUserWithoutRoles(t *testing.T) {
	for _, r := range publishRoutes {
		for id, want := range map[string]int{publishEntryID: http.StatusConflict, authzMalformedID: http.StatusBadRequest, authzUnknownID: http.StatusNotFound} {
			t.Run(r.name+" "+id, func(t *testing.T) {
				// A source the route rejects, so the admin's answer for the real id is 409.
				from := content.StatusDraft
				if slices.Contains(r.sources, from) {
					from = content.StatusArchived
					if slices.Contains(r.sources, from) {
						t.Fatal("route accepts every status")
					}
				}
				none := newPublishSession(t, from)
				before := none.repo.items[0]
				requireForbidden(t, none.call(r, id))
				none.requireRowUnchanged(t, before)

				admin := newPublishSession(t, from, authTestSystemRole(t, rbactest.Admin))
				requireAuthTestStatus(t, admin.call(r, id), want)
			})
		}
	}
}

// TestPublishRoutesNeedContentPublish: a custom role with content.update (or
// with every other permission) but without content.publish gets 403 on all six
// routes; content.publish alone is enough.
func TestPublishRoutesNeedContentPublish(t *testing.T) {
	for _, r := range publishRoutes {
		for name, role := range map[string]authTestRole{
			"only content.update":       authzRole("updater", rbac.ContentUpdate),
			"everything but publish":    authzRole("all-but-publish", permissionsExcept(rbac.ContentPublish)...),
			"read create update delete": authzRole("crud", rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete),
		} {
			t.Run(r.name+" "+name, func(t *testing.T) {
				s := newPublishSession(t, r.sources[0], role)
				before := s.repo.items[0]
				requireForbidden(t, s.call(r, publishEntryID))
				s.requireRowUnchanged(t, before)
			})
		}
		t.Run(r.name+" only content.publish", func(t *testing.T) {
			s := newPublishSession(t, r.sources[0], authzRole("publisher", rbac.ContentPublish))
			requireAuthTestStatus(t, s.call(r, publishEntryID), http.StatusOK)
		})
	}
}

func TestPublishSystemRoleMatrix(t *testing.T) {
	want := map[string]bool{rbactest.Admin: true, rbactest.Editor: true, rbactest.Viewer: false}
	for name, has := range want {
		if got := slices.Contains(authTestSystemRole(t, name).Permissions, rbac.ContentPublish); got != has {
			t.Errorf("%s holds content.publish = %v, want %v", name, got, has)
		}
	}
}

func TestPublishRoutesAuthorizerErrorIs500WithoutDetail(t *testing.T) {
	for _, r := range publishRoutes {
		t.Run(r.name, func(t *testing.T) {
			s := newPublishSession(t, r.sources[0], authTestSystemRole(t, rbactest.Admin))
			s.checker.err = errors.New("permission store down: password=hunter2")
			before := s.repo.items[0]
			response := s.call(r, publishEntryID)
			requireErrorEnvelope(t, response, http.StatusInternalServerError, "INTERNAL_ERROR")
			if body := response.Body.String(); strings.Contains(body, "hunter2") || strings.Contains(body, "store") {
				t.Fatalf("500 leaks detail: %s", body)
			}
			s.requireRowUnchanged(t, before)
		})
	}
}

func TestPublishRoutesRequireSession(t *testing.T) {
	for _, r := range publishRoutes {
		t.Run(r.name, func(t *testing.T) {
			s := newPublishSession(t, r.sources[0], authTestSystemRole(t, rbactest.Admin))
			s.checker.calls = 0
			before := s.repo.items[0]
			response := s.do(http.MethodPost, r.path(publishEntryID), r.body(), nil,
				map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": s.token, "Content-Type": "application/json"})
			requireErrorEnvelope(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
			requireAuthorizerNotAsked(t, s.authTestFixture)
			s.requireRowUnchanged(t, before)
		})
	}
}

// TestPublishRoutesCSRFAndOriginBeforeAuthorizer: a rejected CSRF token or
// Origin is 403 and the permission checker is never asked.
func TestPublishRoutesCSRFAndOriginBeforeAuthorizer(t *testing.T) {
	for _, r := range publishRoutes {
		for _, tc := range []struct {
			name    string
			headers func(token string) map[string]string
		}{
			{"missing X-CSRF-Token", func(string) map[string]string { return map[string]string{"Origin": authTestOrigin} }},
			{"wrong X-CSRF-Token", func(tok string) map[string]string {
				return map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": "wrong-" + tok}
			}},
			{"foreign Origin", func(tok string) map[string]string {
				return map[string]string{"Origin": "https://evil.example.test", "X-CSRF-Token": tok}
			}},
			{"no Origin and no Referer", func(tok string) map[string]string { return map[string]string{"X-CSRF-Token": tok} }},
		} {
			t.Run(r.name+" "+tc.name, func(t *testing.T) {
				s := newPublishSession(t, r.sources[0], authTestSystemRole(t, rbactest.Admin))
				s.checker.calls = 0
				before := s.repo.items[0]
				headers := tc.headers(s.token)
				headers["Content-Type"] = "application/json"
				requireErrorEnvelope(t, s.do(http.MethodPost, r.path(publishEntryID), r.body(), s.cookie, headers), http.StatusForbidden, "FORBIDDEN")
				requireAuthorizerNotAsked(t, s.authTestFixture)
				s.requireRowUnchanged(t, before)
			})
		}
	}
}

func TestPublishRoutesIDAndNotFound(t *testing.T) {
	for _, r := range publishRoutes {
		for _, from := range publishStatuses {
			t.Run(r.name+" "+string(from), func(t *testing.T) {
				s := newPublishSession(t, from, authTestSystemRole(t, rbactest.Admin))
				requireErrorEnvelope(t, s.call(r, authzMalformedID), http.StatusBadRequest, "VALIDATION_ERROR")
				requireErrorEnvelope(t, s.call(r, authzUnknownID), http.StatusNotFound, "NOT_FOUND")
				// Soft-deleted: 404 also when the status is a wrong source.
				s.repo.deleted = map[string]bool{publishEntryID: true}
				requireErrorEnvelope(t, s.call(r, publishEntryID), http.StatusNotFound, "NOT_FOUND")
			})
		}
	}
}

// TestPublishJourneyThroughTheRouter walks one entry through the lifecycle
// over HTTP as an admin and checks the 9-field object and the PATCH rules.
func TestPublishJourneyThroughTheRouter(t *testing.T) {
	f := newAdminAuthTestFixture(t)
	cookie, token := f.login(t)
	headers := map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": token, "Content-Type": "application/json"}
	created := f.createOne(t, cookie, token)
	path := "/api/v1/contents/" + created.ID

	step := func(name, body string, want int) map[string]any {
		t.Helper()
		response := f.do(http.MethodPost, path+"/"+name, body, cookie, headers)
		requireAuthTestStatus(t, response, want)
		requireAuthTestNoStore(t, response)
		if want != http.StatusOK {
			return nil
		}
		return requireNineKeys(t, response)
	}
	if d := step("publish", "", http.StatusOK); d["status"] != "published" || d["published_at"] == nil || d["scheduled_at"] != nil {
		t.Fatalf("publish = %v", d)
	}
	step("publish", "", http.StatusConflict)

	// PATCH keeps status and published_at; a different status is rejected.
	response := f.do(http.MethodPatch, path, `{"title":"Renamed"}`, cookie, headers)
	requireAuthTestStatus(t, response, http.StatusOK)
	if d := requireNineKeys(t, response); d["status"] != "published" || d["published_at"] == nil || d["title"] != "Renamed" {
		t.Fatalf("patch = %v", d)
	}
	requireErrorEnvelope(t, f.do(http.MethodPatch, path, `{"status":"draft"}`, cookie, headers), http.StatusBadRequest, "VALIDATION_ERROR")
	requireAuthTestStatus(t, f.do(http.MethodPatch, path, `{"status":"published"}`, cookie, headers), http.StatusOK)

	if d := step("unpublish", "", http.StatusOK); d["status"] != "draft" || d["published_at"] != nil {
		t.Fatalf("unpublish = %v", d)
	}
	at := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	if d := step("schedule", `{"scheduled_at":"`+at+`"}`, http.StatusOK); d["status"] != "scheduled" || d["scheduled_at"] != at {
		t.Fatalf("schedule = %v", d)
	}
	if d := step("cancel-schedule", "", http.StatusOK); d["status"] != "draft" || d["scheduled_at"] != nil {
		t.Fatalf("cancel-schedule = %v", d)
	}
	if d := step("archive", "", http.StatusOK); d["status"] != "archived" {
		t.Fatalf("archive = %v", d)
	}
	if d := step("restore", "", http.StatusOK); d["status"] != "draft" {
		t.Fatalf("restore = %v", d)
	}

	// POST accepts only draft.
	for _, status := range []string{"published", "scheduled", "archived", "foo"} {
		before := len(f.repo.items)
		requireErrorEnvelope(t, f.do(http.MethodPost, "/api/v1/contents", `{"title":"x","slug":"x-`+status+`","status":"`+status+`"}`, cookie, headers), http.StatusBadRequest, "VALIDATION_ERROR")
		if len(f.repo.items) != before {
			t.Fatalf("POST status %q created content", status)
		}
	}
}
