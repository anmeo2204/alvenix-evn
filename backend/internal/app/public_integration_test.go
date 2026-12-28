package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	contentpg "golang-core/backend/internal/modules/content/postgres"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/rbac"
	rbacpg "golang-core/backend/internal/modules/rbac/postgres"
)

// TestIntegrationPublicContentAPI drives the real router over real PostgreSQL
// through the Admin routes that change status and the two public routes.
func TestIntegrationPublicContentAPI(t *testing.T) {
	env := e2eSetup(t)
	// Rebuild the router of cmd/api with the public handler appended; the pool,
	// identity service and schema are the ones e2eSetup prepared.
	repo := contentpg.New(env.pool)
	auth := identityhttp.New(env.identity, e2eOrigin, false, nil)
	authz := rbac.NewAuthorizationService(rbacpg.New(env.pool))
	env.router = NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), env.pool, 2*time.Second, auth,
		contenthttp.New(content.NewService(repo), auth.Auth(), auth.CSRF(), authz),
		contenthttp.NewPublic(content.NewPublicService(repo)))

	adminUser := env.newUser(t, "public-admin@example.test")
	env.bootstrapAdmin(t, adminUser.email)
	admin := env.login(t, adminUser)

	publish := func(slug string) string {
		c := env.createContent(t, admin, slug)
		env.do(admin, http.MethodPost, "/contents/"+c.ID+"/publish", nil).want(t, http.StatusOK)
		return c.ID
	}
	type listBody struct {
		Items      []map[string]any `json:"items"`
		Pagination map[string]int   `json:"pagination"`
	}
	list := func(query string, opts ...e2eOption) (e2eResp, listBody) {
		t.Helper()
		r := env.do(nil, http.MethodGet, "/public/contents"+query, nil, opts...).want(t, http.StatusOK)
		requireHeaderNoStore(t, r)
		var body listBody
		r.data(t, &body)
		return r, body
	}
	slugs := func(b listBody) []string {
		out := []string{}
		for _, item := range b.Items {
			out = append(out, item["slug"].(string))
		}
		return out
	}

	// Data in every state: published p1..p3 (publish order = visible order
	// reversed), a draft, an archived, a scheduled with a passed scheduled_at,
	// and a published-then-deleted entry.
	publish("p1")
	publish("p2")
	p3 := publish("p3")
	env.createContent(t, admin, "a-draft")
	archived := env.createContent(t, admin, "a-archived")
	env.do(admin, http.MethodPost, "/contents/"+archived.ID+"/archive", nil).want(t, http.StatusOK)
	deleted := publish("a-deleted")
	env.do(admin, http.MethodDelete, "/contents/"+deleted, nil).want(t, http.StatusNoContent)
	due := env.createContent(t, admin, "a-due")
	env.do(admin, http.MethodPost, "/contents/"+due.ID+"/schedule", map[string]string{"scheduled_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}).want(t, http.StatusOK)
	if _, err := env.pool.Exec(env.ctx, `UPDATE contents SET scheduled_at = now() - interval '1 hour' WHERE id = $1`, due.ID); err != nil {
		t.Fatalf("backdate scheduled_at: %v", err)
	}

	// C1: list.
	_, body := list("")
	if got := slugs(body); !slices.Equal(got, []string{"p3", "p2", "p1"}) {
		t.Fatalf("list slugs = %v", got)
	}
	if want := map[string]int{"page": 1, "per_page": 20, "total": 3, "total_pages": 1}; !reflect.DeepEqual(body.Pagination, want) {
		t.Fatalf("pagination = %v", body.Pagination)
	}
	for _, item := range body.Items {
		keys := make([]string, 0, len(item))
		for k := range item {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"body", "id", "published_at", "slug", "title"}; !slices.Equal(keys, want) {
			t.Fatalf("item keys = %v", keys)
		}
	}

	// C3: pagination, ignored parameters, invalid values.
	_, page2 := list("?page=2&per_page=2")
	if got := slugs(page2); !slices.Equal(got, []string{"p1"}) || page2.Pagination["total_pages"] != 2 {
		t.Fatalf("page 2: %v %v", got, page2.Pagination)
	}
	_, beyond := list("?page=50")
	if len(beyond.Items) != 0 || beyond.Pagination["total"] != 3 || beyond.Pagination["page"] != 50 {
		t.Fatalf("beyond last: %+v", beyond)
	}
	plain, _ := list("")
	for _, q := range []string{"?status=draft", "?status=archived", "?sort=title&order=asc", "?category_id=nope&tag_id=nope"} {
		ignored, _ := list(q)
		if string(ignored.body) != string(plain.body) {
			t.Fatalf("query %s changed the response", q)
		}
	}
	for q, code := range map[string]string{"?page=x": "type", "?page=0": "min", "?per_page=101": "max", "?per_page=0": "min"} {
		r := env.do(nil, http.MethodGet, "/public/contents"+q, nil)
		field := "page"
		if strings.HasPrefix(q, "?per_page") {
			field = "per_page"
		}
		r.wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", field, code)
		requireHeaderNoStore(t, r)
	}

	// C2: detail and the identical 404 matrix.
	detail := env.do(nil, http.MethodGet, "/public/contents/p3", nil).want(t, http.StatusOK)
	requireHeaderNoStore(t, detail)
	var one map[string]any
	detail.data(t, &one)
	if len(one) != 5 || one["id"] != p3 || one["slug"] != "p3" {
		t.Fatalf("detail = %v", one)
	}
	var wantMiss string
	for _, slug := range []string{"a-draft", "a-archived", "a-deleted", "a-due", "unknown-slug", "Bad_Slug", "a%2Fb", strings.Repeat("a", 256)} {
		r := env.do(nil, http.MethodGet, "/public/contents/"+slug, nil)
		r.wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
		requireHeaderNoStore(t, r)
		var f struct {
			Error map[string]any `json:"error"`
		}
		if err := json.Unmarshal(r.body, &f); err != nil {
			t.Fatal(err)
		}
		if _, has := f.Error["details"]; has {
			t.Fatalf("404 for %.20s has details", slug)
		}
		raw, _ := json.Marshal(f.Error)
		if wantMiss == "" {
			wantMiss = string(raw)
		} else if string(raw) != wantMiss {
			t.Fatalf("404 for %.20s differs: %s vs %s", slug, raw, wantMiss)
		}
	}

	// C4: a session of any user gives the same result as no session.
	viewer := env.newUser(t, "public-viewer@example.test")
	viewerSession := env.login(t, viewer)
	withSession := env.do(viewerSession, http.MethodGet, "/public/contents", nil).want(t, http.StatusOK)
	if string(withSession.body) != string(plain.body) {
		t.Fatal("a session changed the public list")
	}
	list("", e2eCookieValue("not-a-real-session"))

	// C6: writes are 405 with no-store and the error envelope.
	for _, path := range []string{"/public/contents", "/public/contents/p3"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			r := env.do(admin, method, path, nil)
			r.wantError(t, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "", "")
			requireHeaderNoStore(t, r)
		}
	}

	// C5: unpublish and archive take effect on the next request.
	p1 := env.do(nil, http.MethodGet, "/public/contents/p1", nil).want(t, http.StatusOK)
	var p1Data map[string]any
	p1.data(t, &p1Data)
	env.do(admin, http.MethodPost, "/contents/"+p1Data["id"].(string)+"/unpublish", nil).want(t, http.StatusOK)
	env.do(nil, http.MethodGet, "/public/contents/p1", nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
	env.do(admin, http.MethodPost, "/contents/"+p3+"/archive", nil).want(t, http.StatusOK)
	env.do(nil, http.MethodGet, "/public/contents/p3", nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
	if _, after := list(""); !slices.Equal(slugs(after), []string{"p2"}) || after.Pagination["total"] != 1 {
		t.Fatalf("after unpublish and archive: %v", slugs(after))
	}

	// The due scheduled entry appears only once the worker publishes it.
	env.do(nil, http.MethodGet, "/public/contents/a-due", nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
	if n, err := repo.PublishDue(env.ctx, 50); err != nil || n != 1 {
		t.Fatalf("PublishDue = %d, %v", n, err)
	}
	env.do(nil, http.MethodGet, "/public/contents/a-due", nil).want(t, http.StatusOK)
	if _, after := list(""); !slices.Equal(slugs(after), []string{"a-due", "p2"}) {
		t.Fatalf("after PublishDue: %v", slugs(after))
	}

	// C7: the Admin routes still need a session.
	env.do(nil, http.MethodGet, "/contents", nil).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
}

func requireHeaderNoStore(t *testing.T, r e2eResp) {
	t.Helper()
	if got := r.header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("%s %s (status %d): Cache-Control = %q", r.method, r.path, r.status, got)
	}
}
