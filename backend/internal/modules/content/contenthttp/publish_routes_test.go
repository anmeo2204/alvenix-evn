package contenthttp

import (
	"errors"
	"github.com/gin-gonic/gin"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/shared/apperror"
)

const (
	missingID = "00000000-0000-4000-8000-0000000000ff"
	oldSched  = "2026-12-01T00:00:00Z"
	oldPub    = "2026-01-05T06:07:08Z"
)

var allStatuses = []content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished, content.StatusArchived}

var nineFields = []string{"id", "title", "slug", "body", "status", "scheduled_at", "published_at", "created_at", "updated_at"}

// pubEntry is a live entry with the lifecycle columns the status requires.
func pubEntry(id string, status content.Status) content.Content {
	c := content.Content{
		ID: id, Title: "Title", Slug: "slug-" + id[len(id)-4:], Body: "body", Status: status,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}
	switch status {
	case content.StatusScheduled:
		at, _ := time.Parse(time.RFC3339, oldSched)
		c.ScheduledAt = &at
	case content.StatusPublished:
		at, _ := time.Parse(time.RFC3339, oldPub)
		c.PublishedAt = &at
	}
	return c
}

func repoWith(status content.Status) *memoryRepo {
	return &memoryRepo{items: []content.Content{pubEntry(existingID, status)}}
}

func futureTime() time.Time { return time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second) }

func scheduleBody(at time.Time) string { return `{"scheduled_at":"` + at.Format(time.RFC3339) + `"}` }

func transitionPath(id, name string) string { return "/api/v1/contents/" + id + "/" + name }

// requireError checks status, error code, request_id and no-store of one
// response, and returns the field details.
func requireError(t *testing.T, label string, got reply, status int, code string) []apperror.FieldError {
	t.Helper()
	requireNoStore(t, label, got, status)
	gotCode, details := got.errorBody(t) // also requires request_id
	if gotCode != code {
		t.Fatalf("%s: error code %q want %q: %s", label, gotCode, code, got.raw)
	}
	return details
}

func dataOf(t *testing.T, got reply) map[string]any {
	t.Helper()
	var body struct{ Data map[string]any }
	got.decode(t, &body)
	return body.Data
}

// requireNineFields checks the exact key set and the null or RFC 3339 UTC form
// of the two lifecycle fields.
func requireNineFields(t *testing.T, d map[string]any) {
	t.Helper()
	var keys []string
	for k := range d {
		keys = append(keys, k)
	}
	want := slices.Clone(nineFields)
	slices.Sort(keys)
	slices.Sort(want)
	if !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for _, field := range []string{"scheduled_at", "published_at", "created_at", "updated_at"} {
		v := d[field]
		if v == nil {
			if field == "created_at" || field == "updated_at" {
				t.Fatalf("%s is null", field)
			}
			continue
		}
		text, ok := v.(string)
		if _, err := time.Parse(time.RFC3339, text); !ok || err != nil || !strings.HasSuffix(text, "Z") {
			t.Fatalf("%s = %v, want RFC 3339 UTC", field, v)
		}
	}
}

// transitionRoute describes one route: the request body it is called with and
// the result for every valid source status.
type transitionRoute struct {
	name string
	body func() string
	// ok maps a valid source status to the expected result.
	ok map[content.Status]transitionResult
}

type transitionResult struct {
	status    content.Status
	scheduled string // expected scheduled_at ("" means null; "<new>" the requested time)
	published string // expected published_at ("" means null)
}

const newSchedule = "<new>"

var publishedByTransition = transitionNow.UTC().Format(time.RFC3339)

// transitionRoutes is the lifecycle transition table of P08.1 as the six HTTP
// routes expose it.
var transitionRoutes = []transitionRoute{
	{"publish", junkBody, map[content.Status]transitionResult{
		content.StatusDraft:     {content.StatusPublished, "", publishedByTransition},
		content.StatusScheduled: {content.StatusPublished, "", publishedByTransition},
	}},
	{"schedule", nil, map[content.Status]transitionResult{
		content.StatusDraft:     {content.StatusScheduled, newSchedule, ""},
		content.StatusScheduled: {content.StatusScheduled, newSchedule, ""},
	}},
	{"cancel-schedule", junkBody, map[content.Status]transitionResult{
		content.StatusScheduled: {content.StatusDraft, "", ""},
	}},
	{"unpublish", junkBody, map[content.Status]transitionResult{
		content.StatusPublished: {content.StatusDraft, "", ""},
	}},
	{"archive", junkBody, map[content.Status]transitionResult{
		content.StatusDraft:     {content.StatusArchived, "", ""},
		content.StatusScheduled: {content.StatusArchived, "", ""},
		content.StatusPublished: {content.StatusArchived, "", ""},
	}},
	{"restore", junkBody, map[content.Status]transitionResult{
		content.StatusArchived: {content.StatusDraft, "", ""},
	}},
}

// junkBody proves that the five body-less routes ignore the request body.
func junkBody() string { return "this is not json" }

func (r transitionRoute) requestBody(at time.Time) string {
	if r.body == nil {
		return scheduleBody(at)
	}
	return r.body()
}

func call(router *gin.Engine, id, name, body string) reply {
	return do(router, http.MethodPost, transitionPath(id, name), body, writeHeaders)
}

func TestTransitionRoutesEverySourceStatus(t *testing.T) {
	for _, route := range transitionRoutes {
		for _, from := range allStatuses {
			t.Run(route.name+" from "+string(from), func(t *testing.T) {
				repo := repoWith(from)
				before := repo.items[0]
				at := futureTime()
				got := call(newRouter(repo), existingID, route.name, route.requestBody(at))
				want, valid := route.ok[from]
				if !valid {
					requireError(t, "invalid source", got, http.StatusConflict, "CONFLICT")
					if !reflect.DeepEqual(repo.items[0], before) {
						t.Fatalf("row changed: %+v -> %+v", before, repo.items[0])
					}
					if strings.Contains(got.raw, "details") {
						t.Fatalf("409 carries field details: %s", got.raw)
					}
					return
				}
				requireNoStore(t, "valid source", got, http.StatusOK)
				d := dataOf(t, got)
				requireNineFields(t, d)
				if d["id"] != existingID || d["status"] != string(want.status) || d["title"] != "Title" || d["body"] != "body" {
					t.Fatalf("data = %v", d)
				}
				wantScheduled := any(nil)
				if want.scheduled == newSchedule {
					wantScheduled = at.Format(time.RFC3339)
				}
				wantPublished := any(nil)
				if want.published != "" {
					wantPublished = want.published
				}
				if d["scheduled_at"] != wantScheduled || d["published_at"] != wantPublished {
					t.Fatalf("scheduled_at=%v published_at=%v, want %v and %v", d["scheduled_at"], d["published_at"], wantScheduled, wantPublished)
				}
				if d["updated_at"] == before.UpdatedAt.Format(time.RFC3339) || d["created_at"] != before.CreatedAt.Format(time.RFC3339) {
					t.Fatalf("timestamps: %v", d)
				}
				if repo.transitions != 1 {
					t.Fatalf("repository saw %d transitions", repo.transitions)
				}
			})
		}
	}
}

func TestTransitionRoutesAcceptUpperCaseID(t *testing.T) {
	repo := repoWith(content.StatusDraft)
	got := call(newRouter(repo), strings.ToUpper(existingID), "publish", "")
	requireNoStore(t, "upper-case id", got, http.StatusOK)
	if d := dataOf(t, got); d["id"] != existingID {
		t.Fatalf("id = %v", d["id"])
	}
}

func TestTransitionRoutesRejectInvalidID(t *testing.T) {
	for _, route := range transitionRoutes {
		for _, id := range []string{"abc", "123", existingID + "0", "not-a-uuid", "title;DROP%20TABLE%20contents"} {
			t.Run(route.name+" "+id, func(t *testing.T) {
				repo := repoWith(content.StatusDraft)
				got := call(newRouter(repo), id, route.name, route.requestBody(futureTime()))
				details := requireError(t, id, got, http.StatusBadRequest, "VALIDATION_ERROR")
				if want := []apperror.FieldError{{Field: "id", Code: "uuid"}}; !reflect.DeepEqual(details, want) {
					t.Fatalf("details = %+v", details)
				}
				if repo.transitions != 0 {
					t.Fatal("invalid id reached the repository")
				}
			})
		}
	}
}

// TestTransitionRoutesNotFound: a missing and a soft-deleted entry are 404 for
// every route, also when the status would be a wrong source (404 wins over 409).
func TestTransitionRoutesNotFound(t *testing.T) {
	for _, route := range transitionRoutes {
		t.Run(route.name+" missing", func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			got := call(newRouter(repo), missingID, route.name, route.requestBody(futureTime()))
			requireError(t, "missing", got, http.StatusNotFound, "NOT_FOUND")
		})
		for _, from := range allStatuses {
			t.Run(route.name+" deleted "+string(from), func(t *testing.T) {
				repo := repoWith(from)
				repo.deleted = map[string]bool{existingID: true}
				before := repo.items[0]
				got := call(newRouter(repo), existingID, route.name, route.requestBody(futureTime()))
				requireError(t, "deleted", got, http.StatusNotFound, "NOT_FOUND")
				if !reflect.DeepEqual(repo.items[0], before) {
					t.Fatal("deleted row changed")
				}
			})
		}
	}
}

func TestTransitionRoutesRequireSession(t *testing.T) {
	for _, route := range transitionRoutes {
		t.Run(route.name, func(t *testing.T) {
			repo, authz := repoWith(content.StatusDraft), grant(rbac.ContentPublish)
			headers := map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin, "Content-Type": "application/json"}
			got := do(newRouterWith(repo, authz), http.MethodPost, transitionPath(existingID, route.name), route.requestBody(futureTime()), headers)
			requireError(t, "no session", got, http.StatusUnauthorized, "UNAUTHORIZED")
			if repo.transitions != 0 || len(authz.asked) != 0 {
				t.Fatalf("transitions=%d asked=%v", repo.transitions, authz.asked)
			}
		})
	}
}

// TestTransitionRoutesCSRFBeforeAuthorizer: a bad token or Origin is 403 and
// the authorizer is never consulted.
func TestTransitionRoutesCSRFBeforeAuthorizer(t *testing.T) {
	for _, route := range transitionRoutes {
		for name, drop := range map[string]func(map[string]string){
			"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
			"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
			"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
			"no origin":     func(h map[string]string) { delete(h, "Origin") },
		} {
			t.Run(route.name+" "+name, func(t *testing.T) {
				repo, authz := repoWith(content.StatusDraft), grant(rbac.ContentPublish)
				headers := map[string]string{}
				for k, v := range writeHeaders {
					headers[k] = v
				}
				drop(headers)
				before := repo.items[0]
				got := do(newRouterWith(repo, authz), http.MethodPost, transitionPath(existingID, route.name), route.requestBody(futureTime()), headers)
				requireError(t, name, got, http.StatusForbidden, "FORBIDDEN")
				if len(authz.asked) != 0 || repo.transitions != 0 || !reflect.DeepEqual(repo.items[0], before) {
					t.Fatalf("asked=%v transitions=%d", authz.asked, repo.transitions)
				}
			})
		}
	}
}

func TestTransitionRoutesRequireContentPublish(t *testing.T) {
	for _, route := range transitionRoutes {
		t.Run(route.name, func(t *testing.T) {
			// Every content permission except publish: still 403, row unchanged,
			// also for an invalid and for a missing id.
			for _, id := range []string{existingID, "not-a-uuid", missingID} {
				repo := repoWith(content.StatusDraft)
				before := repo.items[0]
				authz := grant(rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete, rbac.ContentRestore, rbac.ContentPurge)
				got := call(newRouterWith(repo, authz), id, route.name, route.requestBody(futureTime()))
				requireError(t, "no content.publish "+id, got, http.StatusForbidden, "FORBIDDEN")
				if repo.transitions != 0 || !reflect.DeepEqual(repo.items[0], before) {
					t.Fatal("denied request changed or reached the repository")
				}
				if !slices.Equal(authz.asked, []rbac.Permission{rbac.ContentPublish}) {
					t.Fatalf("asked %v, want only content.publish", authz.asked)
				}
			}
			// content.publish alone is enough for a draft that the route accepts.
			from := content.StatusDraft
			if _, ok := route.ok[from]; !ok {
				for s := range route.ok {
					from = s
				}
			}
			repo, authz := repoWith(from), grant(rbac.ContentPublish)
			requireNoStore(t, "content.publish only", call(newRouterWith(repo, authz), existingID, route.name, route.requestBody(futureTime())), http.StatusOK)
		})
	}
}

func TestTransitionRoutesFailClosedOnAuthorizerError(t *testing.T) {
	for _, route := range transitionRoutes {
		t.Run(route.name, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			authz := grant(rbac.ContentPublish)
			authz.err = errors.New("checker down: password=hunter2")
			before := repo.items[0]
			got := call(newRouterWith(repo, authz), existingID, route.name, route.requestBody(futureTime()))
			requireError(t, "authorizer error", got, http.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(got.raw, "hunter2") || strings.Contains(got.raw, "checker") || repo.transitions != 0 || !reflect.DeepEqual(repo.items[0], before) {
				t.Fatalf("leak or write: %s", got.raw)
			}
		})
	}
}

func TestTransitionRoutesRepositoryErrorIs500(t *testing.T) {
	for _, route := range transitionRoutes {
		t.Run(route.name, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			repo.transitionErr = errors.New("connection refused: secret-dsn")
			got := call(newRouter(repo), existingID, route.name, route.requestBody(futureTime()))
			requireError(t, "repository error", got, http.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(got.raw, "secret-dsn") || strings.Contains(got.raw, "refused") {
				t.Fatalf("error detail leaked: %s", got.raw)
			}
		})
	}
}

func TestScheduleBodyErrors(t *testing.T) {
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	for name, tc := range map[string]struct {
		body, code string
		echoed     string // client text that must not appear in the response
	}{
		"missing key":      {`{}`, "required", ""},
		"other key only":   {`{"other":"x"}`, "required", ""},
		"null":             {`{"scheduled_at":null}`, "required", ""},
		"number":           {`{"scheduled_at":12345}`, "type", "12345"},
		"bool":             {`{"scheduled_at":true}`, "type", ""},
		"object":           {`{"scheduled_at":{"x":"obj-marker"}}`, "type", "obj-marker"},
		"array":            {`{"scheduled_at":["arr-marker"]}`, "type", "arr-marker"},
		"free text":        {`{"scheduled_at":"tomorrow-marker"}`, "format", "tomorrow-marker"},
		"empty string":     {`{"scheduled_at":""}`, "format", ""},
		"date only":        {`{"scheduled_at":"2099-01-02"}`, "format", "2099-01-02"},
		"space separated":  {`{"scheduled_at":"2099-01-02 03:04:05Z"}`, "format", "2099-01-02 03:04:05"},
		"no zone":          {`{"scheduled_at":"2099-01-02T03:04:05"}`, "format", "2099-01-02T03:04:05"},
		"lowercase t":      {`{"scheduled_at":"2099-01-02t03:04:05z"}`, "format", "2099-01-02t03:04:05z"},
		"bad month":        {`{"scheduled_at":"2099-13-02T03:04:05Z"}`, "format", "2099-13-02T03:04:05Z"},
		"in the past":      {`{"scheduled_at":"` + past + `"}`, "min", past},
		"far past":         {`{"scheduled_at":"2001-02-03T04:05:06Z"}`, "min", "2001-02-03T04:05:06Z"},
		"year one":         {`{"scheduled_at":"0001-01-01T00:00:00Z"}`, "min", "0001-01-01T00:00:00Z"},
		"past with offset": {`{"scheduled_at":"2001-02-03T04:05:06+07:00"}`, "min", "2001-02-03T04:05:06+07:00"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			before := repo.items[0]
			got := call(newRouter(repo), existingID, "schedule", tc.body)
			details := requireError(t, name, got, http.StatusBadRequest, "VALIDATION_ERROR")
			if want := []apperror.FieldError{{Field: "scheduled_at", Code: tc.code}}; !reflect.DeepEqual(details, want) {
				t.Fatalf("details = %+v, want %+v", details, want)
			}
			if tc.echoed != "" && strings.Contains(got.raw, tc.echoed) {
				t.Fatalf("response echoes the client value: %s", got.raw)
			}
			if repo.transitions != 0 || !reflect.DeepEqual(repo.items[0], before) {
				t.Fatal("invalid schedule changed or reached the repository")
			}
		})
	}
}

func TestScheduleBadJSONIsValidationError(t *testing.T) {
	const limit = 1 << 20
	prefix, suffix := `{"scheduled_at":"`, `"}`
	for name, body := range map[string]string{
		"empty":      "",
		"malformed":  `{"scheduled_at":`,
		"null":       "null",
		"array":      `[]`,
		"two values": scheduleBody(futureTime()) + `{}`,
		"over 1 MiB": prefix + strings.Repeat("x", limit) + suffix,
	} {
		t.Run(name, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			got := call(newRouter(repo), existingID, "schedule", body)
			requireError(t, name, got, http.StatusBadRequest, "VALIDATION_ERROR")
			if repo.transitions != 0 {
				t.Fatal("bad body reached the repository")
			}
		})
	}
}

// TestScheduleInvalidIDWinsOverBody: only the id error is reported.
func TestScheduleInvalidIDWinsOverBody(t *testing.T) {
	for name, body := range map[string]string{
		"valid":     scheduleBody(futureTime()),
		"missing":   `{}`,
		"past":      `{"scheduled_at":"2001-01-01T00:00:00Z"}`,
		"malformed": `{"scheduled_at":`,
		"empty":     "",
	} {
		t.Run(name, func(t *testing.T) {
			got := call(newRouter(repoWith(content.StatusDraft)), "not-a-uuid", "schedule", body)
			details := requireError(t, name, got, http.StatusBadRequest, "VALIDATION_ERROR")
			if want := []apperror.FieldError{{Field: "id", Code: "uuid"}}; !reflect.DeepEqual(details, want) {
				t.Fatalf("details = %+v", details)
			}
		})
	}
}

func TestScheduleAcceptsRFC3339Forms(t *testing.T) {
	base := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second)
	for name, text := range map[string]string{
		"utc":              base.Format(time.RFC3339),
		"offset":           base.In(time.FixedZone("ICT", 7*3600)).Format(time.RFC3339),
		"negative offset":  base.In(time.FixedZone("PST", -8*3600)).Format(time.RFC3339),
		"fraction":         base.Format("2006-01-02T15:04:05.123456Z07:00"),
		"fraction, offset": base.In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02T15:04:05.999999999Z07:00"),
	} {
		t.Run(name, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			got := call(newRouter(repo), existingID, "schedule", `{"scheduled_at":"`+text+`"}`)
			requireNoStore(t, name, got, http.StatusOK)
			sent, err := time.Parse(time.RFC3339, text)
			if err != nil || len(repo.scheduledWith) != 1 || !repo.scheduledWith[0].Equal(sent) || repo.scheduledWith[0].Location() != time.UTC {
				t.Fatalf("repository received %v for %s (%v)", repo.scheduledWith, text, err)
			}
			d := dataOf(t, got)
			requireNineFields(t, d)
			if d["scheduled_at"] != sent.UTC().Format(time.RFC3339Nano) {
				t.Fatalf("scheduled_at = %v, want %s", d["scheduled_at"], sent.UTC().Format(time.RFC3339Nano))
			}
		})
	}
}

func TestScheduleReschedulesAScheduledEntry(t *testing.T) {
	repo := repoWith(content.StatusScheduled)
	if got := repo.items[0].ScheduledAt.Format(time.RFC3339); got != oldSched {
		t.Fatalf("fixture scheduled_at = %s", got)
	}
	at := futureTime().Add(24 * time.Hour)
	got := call(newRouter(repo), existingID, "schedule", scheduleBody(at))
	requireNoStore(t, "reschedule", got, http.StatusOK)
	d := dataOf(t, got)
	if d["status"] != "scheduled" || d["scheduled_at"] != at.Format(time.RFC3339) || d["published_at"] != nil {
		t.Fatalf("data = %v", d)
	}
	if stored := repo.items[0]; stored.ScheduledAt == nil || !stored.ScheduledAt.Equal(at) {
		t.Fatalf("stored scheduled_at = %v", stored.ScheduledAt)
	}
	// Reading it back shows the new time.
	read := dataOf(t, do(newRouter(repo), "GET", "/api/v1/contents/"+existingID, "", readHeaders))
	if read["scheduled_at"] != at.Format(time.RFC3339) {
		t.Fatalf("GET scheduled_at = %v", read["scheduled_at"])
	}
}

// TestContentResponsesHaveNineFields covers every Admin response that carries
// a content object.
func TestContentResponsesHaveNineFields(t *testing.T) {
	repo := repoWith(content.StatusPublished)
	// A scheduled row with a non-UTC time proves UTC rendering.
	local := time.Date(2030, 5, 6, 7, 8, 9, 0, time.FixedZone("ICT", 7*3600))
	second := pubEntry("00000000-0000-4000-8000-000000000002", content.StatusScheduled)
	second.ScheduledAt = &local
	repo.items = append(repo.items, second)
	router := newRouter(repo)

	created := post(router, `{"title":"New","slug":"new-one"}`)
	requireNoStore(t, "post", created, http.StatusCreated)
	d := dataOf(t, created)
	requireNineFields(t, d)
	if d["scheduled_at"] != nil || d["published_at"] != nil || d["status"] != "draft" {
		t.Fatalf("created = %v", d)
	}

	got := do(router, "GET", "/api/v1/contents/"+existingID, "", readHeaders)
	requireNoStore(t, "get", got, http.StatusOK)
	d = dataOf(t, got)
	requireNineFields(t, d)
	if d["published_at"] != oldPub || d["scheduled_at"] != nil {
		t.Fatalf("published = %v", d)
	}
	d = dataOf(t, do(router, "GET", "/api/v1/contents/"+second.ID, "", readHeaders))
	requireNineFields(t, d)
	if d["scheduled_at"] != "2030-05-06T00:08:09Z" || d["published_at"] != nil {
		t.Fatalf("scheduled = %v", d)
	}

	var list listBody
	listed := do(router, "GET", "/api/v1/contents", "", readHeaders)
	requireNoStore(t, "list", listed, http.StatusOK)
	listed.decode(t, &list)
	if len(list.Data.Items) != 3 {
		t.Fatalf("items = %d", len(list.Data.Items))
	}
	for _, item := range list.Data.Items {
		requireNineFields(t, item)
	}

	patched := patch(router, existingID, `{"title":"Renamed"}`)
	requireNoStore(t, "patch", patched, http.StatusOK)
	requireNineFields(t, dataOf(t, patched))

	for _, route := range transitionRoutes {
		repo := repoWith(content.StatusDraft)
		from := content.StatusDraft
		if _, ok := route.ok[from]; !ok {
			for s := range route.ok {
				from = s
			}
			repo = repoWith(from)
		}
		got := call(newRouter(repo), existingID, route.name, route.requestBody(futureTime()))
		requireNoStore(t, route.name, got, http.StatusOK)
		requireNineFields(t, dataOf(t, got))
	}
}

func TestListStatusFilterAcceptsAllFourStatuses(t *testing.T) {
	repo := &memoryRepo{}
	for i, s := range allStatuses {
		repo.items = append(repo.items, pubEntry("00000000-0000-4000-8000-00000000000"+string(rune('1'+i)), s))
	}
	for _, status := range allStatuses {
		t.Run(string(status), func(t *testing.T) {
			got := do(newRouter(repo), "GET", "/api/v1/contents?status="+string(status), "", readHeaders)
			requireNoStore(t, "list", got, http.StatusOK)
			if repo.lastList.Status != status {
				t.Fatalf("filter forwarded as %q", repo.lastList.Status)
			}
			var body listBody
			got.decode(t, &body)
			if len(body.Data.Items) != 1 || body.Data.Items[0]["status"] != string(status) {
				t.Fatalf("items = %v", body.Data.Items)
			}
			requireNineFields(t, body.Data.Items[0])
		})
	}
	for _, bad := range []string{"deleted", "Draft", "PUBLISHED", "", "published,draft"} {
		repo.listed = false
		got := do(newRouter(repo), "GET", "/api/v1/contents?status="+bad, "", readHeaders)
		details := requireError(t, bad, got, http.StatusBadRequest, "VALIDATION_ERROR")
		if want := []apperror.FieldError{{Field: "status", Code: "oneof"}}; !reflect.DeepEqual(details, want) || repo.listed {
			t.Fatalf("status=%q details=%+v listed=%v", bad, details, repo.listed)
		}
	}
}

func TestPostStatusRules(t *testing.T) {
	for _, status := range []string{"published", "scheduled", "archived", "foo", "Draft", "DRAFT"} {
		t.Run("status "+status, func(t *testing.T) {
			repo := &memoryRepo{}
			got := post(newRouter(repo), `{"title":"t","slug":"s","status":"`+status+`"}`)
			details := requireError(t, status, got, http.StatusBadRequest, "VALIDATION_ERROR")
			if want := []apperror.FieldError{{Field: "status", Code: "oneof"}}; !reflect.DeepEqual(details, want) || repo.creates != 0 {
				t.Fatalf("details=%+v creates=%d", details, repo.creates)
			}
		})
	}
	for name, body := range map[string]string{
		"absent":  `{"title":"t","slug":"s"}`,
		"draft":   `{"title":"t","slug":"s","status":"draft"}`,
		"empty":   `{"title":"t","slug":"s","status":""}`,
		"ignored": `{"title":"t","slug":"s","scheduled_at":"2099-01-01T00:00:00Z","published_at":"2001-01-01T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			got := post(newRouter(repo), body)
			requireNoStore(t, name, got, http.StatusCreated)
			d := dataOf(t, got)
			requireNineFields(t, d)
			if d["status"] != "draft" || d["scheduled_at"] != nil || d["published_at"] != nil || repo.creates != 1 || repo.items[0].Status != content.StatusDraft {
				t.Fatalf("data = %v", d)
			}
		})
	}
	// A bad status next to other field errors is reported with them.
	got := post(newRouter(&memoryRepo{}), `{"slug":"s","status":"published"}`)
	details := requireError(t, "several", got, http.StatusBadRequest, "VALIDATION_ERROR")
	if want := []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "status", Code: "oneof"}}; !reflect.DeepEqual(details, want) {
		t.Fatalf("details = %+v", details)
	}
}

func TestPatchStatusRules(t *testing.T) {
	for _, tc := range []struct {
		name         string
		current      content.Status
		sent         string
		wantOneOf    bool
		wantSentCode string
	}{
		{"draft to published", content.StatusDraft, "published", true, ""},
		{"published to draft", content.StatusPublished, "draft", true, ""},
		{"draft to scheduled", content.StatusDraft, "scheduled", true, ""},
		{"draft to archived", content.StatusDraft, "archived", true, ""},
		{"archived to draft", content.StatusArchived, "draft", true, ""},
		{"scheduled to published", content.StatusScheduled, "published", true, ""},
		{"unknown", content.StatusDraft, "foo", true, ""},
		{"same draft", content.StatusDraft, "draft", false, ""},
		{"same scheduled", content.StatusScheduled, "scheduled", false, ""},
		{"same published", content.StatusPublished, "published", false, ""},
		{"same archived", content.StatusArchived, "archived", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := repoWith(tc.current)
			before := repo.items[0]
			got := patch(newRouter(repo), existingID, `{"status":"`+tc.sent+`"}`)
			if tc.wantOneOf {
				details := requireError(t, tc.name, got, http.StatusBadRequest, "VALIDATION_ERROR")
				if want := []apperror.FieldError{{Field: "status", Code: "oneof"}}; !reflect.DeepEqual(details, want) {
					t.Fatalf("details = %+v", details)
				}
				if repo.updates != 0 || !reflect.DeepEqual(repo.items[0], before) {
					t.Fatalf("rejected PATCH reached the repository: updates=%d", repo.updates)
				}
				return
			}
			requireNoStore(t, tc.name, got, http.StatusOK)
			d := dataOf(t, got)
			requireNineFields(t, d)
			after := repo.items[0]
			if d["status"] != string(tc.current) || after.Status != tc.current ||
				!reflect.DeepEqual(after.ScheduledAt, before.ScheduledAt) || !reflect.DeepEqual(after.PublishedAt, before.PublishedAt) {
				t.Fatalf("lifecycle changed: %v", d)
			}
		})
	}
}

func TestPatchWithoutStatusKeepsLifecycle(t *testing.T) {
	for _, status := range allStatuses {
		t.Run(string(status), func(t *testing.T) {
			repo := repoWith(status)
			before := repo.items[0]
			got := patch(newRouter(repo), existingID, `{"title":"Renamed","slug":"renamed","body":"b2"}`)
			requireNoStore(t, "patch", got, http.StatusOK)
			d := dataOf(t, got)
			requireNineFields(t, d)
			after := repo.items[0]
			if d["status"] != string(status) || d["title"] != "Renamed" ||
				!reflect.DeepEqual(after.ScheduledAt, before.ScheduledAt) || !reflect.DeepEqual(after.PublishedAt, before.PublishedAt) {
				t.Fatalf("data = %v", d)
			}
			if status == content.StatusPublished && d["published_at"] != oldPub {
				t.Fatalf("published_at = %v, want %s", d["published_at"], oldPub)
			}
			if status == content.StatusScheduled && d["scheduled_at"] != oldSched {
				t.Fatalf("scheduled_at = %v, want %s", d["scheduled_at"], oldSched)
			}
		})
	}
}

func TestPatchStatusNotFoundWinsAndIDFirst(t *testing.T) {
	repo := repoWith(content.StatusDraft)
	got := patch(newRouter(repo), missingID, `{"status":"published"}`)
	requireError(t, "missing", got, http.StatusNotFound, "NOT_FOUND")
	repo.deleted = map[string]bool{existingID: true}
	got = patch(newRouter(repo), existingID, `{"status":"published"}`)
	requireError(t, "deleted", got, http.StatusNotFound, "NOT_FOUND")
	got = patch(newRouter(repo), "not-a-uuid", `{"status":"published"}`)
	details := requireError(t, "bad id", got, http.StatusBadRequest, "VALIDATION_ERROR")
	if want := []apperror.FieldError{{Field: "id", Code: "uuid"}}; !reflect.DeepEqual(details, want) {
		t.Fatalf("details = %+v", details)
	}
	if repo.updates != 0 {
		t.Fatal("rejected PATCH reached Update")
	}
}

func TestPublicationMediaConflictEnvelope(t *testing.T) {
	for _, op := range []string{"publish", "schedule"} {
		t.Run(op, func(t *testing.T) {
			repo := repoWith(content.StatusDraft)
			repo.transitionErr = content.ErrMediaUnavailable
			router := newRouter(repo)
			body := ""
			if op == "schedule" {
				body = scheduleBody(futureTime())
			}
			got := do(router, http.MethodPost, transitionPath(existingID, op), body, writeHeaders)
			requireError(t, op, got, 409, "CONFLICT")
			if repo.items[0].Status != content.StatusDraft {
				t.Fatal("failed transition changed content")
			}
		})
	}
}
