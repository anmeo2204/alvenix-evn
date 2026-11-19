package contenthttp

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/rbac"
)

func (r *memoryRepo) GetMedia(_ context.Context, id string) ([]content.MediaReference, error) {
	if r.live(id) < 0 {
		return nil, content.ErrNotFound
	}
	return []content.MediaReference{}, r.transitionErr
}
func (r *memoryRepo) ReplaceMedia(_ context.Context, id string, refs []content.MediaReference) ([]content.MediaReference, error) {
	if r.live(id) < 0 {
		return nil, content.ErrNotFound
	}
	return refs, r.transitionErr
}
func TestMediaHTTP(t *testing.T) {
	repo := &memoryRepo{items: []content.Content{{ID: existingID}}}
	router := newRouter(repo)
	path := "/api/v1/contents/" + existingID + "/media"
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"empty", `{"media":[]}`, 200},
		{"valid", `{"media":[{"media_id":"` + existingID + `","role":"gallery","position":0}]}`, 200},
		{"absent", `{}`, 400}, {"null", `{"media":null}`, 400},
		{"missing position", `{"media":[{"media_id":"` + existingID + `","role":"gallery"}]}`, 400},
		{"null position", `{"media":[{"media_id":"` + existingID + `","role":"gallery","position":null}]}`, 400},
		{"fraction", `{"media":[{"media_id":"` + existingID + `","role":"gallery","position":0.5}]}`, 400},
		{"embedded", `{"media":[{"media_id":"` + existingID + `","role":"embedded","position":0}]}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := do(router, http.MethodPut, path, tc.body, writeHeaders)
			if got.status != tc.status {
				t.Fatalf("%d %s", got.status, got.raw)
			}
			if tc.status >= 400 && !strings.Contains(got.raw, `"request_id"`) {
				t.Fatal(got.raw)
			}
		})
	}
	got := do(router, http.MethodGet, path, "", readHeaders)
	if got.status != 200 || !strings.Contains(got.raw, `"media":[]`) {
		t.Fatal(got)
	}
	repo.transitionErr = content.ErrMediaUnavailable
	got = do(router, http.MethodPut, path, `{"media":[]}`, writeHeaders)
	if got.status != 409 {
		t.Fatal(got)
	}
	repo.transitionErr = content.ErrMediaNotFound
	got = do(router, http.MethodPut, path, `{"media":[]}`, writeHeaders)
	if got.status != 400 {
		t.Fatal(got)
	}
}
func TestMediaRouteGuardOrder(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, tc := range []struct {
			name    string
			headers map[string]string
			status  int
			asked   int
		}{
			{"anonymous", nil, 401, 0},
			{"session only", readHeaders, 403, 0},
			{"authorized request", writeHeaders, 403, 1},
		} {
			t.Run(method+tc.name, func(t *testing.T) {
				authz := grant()
				router := newRouterWith(&memoryRepo{}, authz)
				got := do(router, method, "/api/v1/contents/bad/media", `{"media":[]}`, tc.headers)
				wantAsked := tc.asked
				if method == http.MethodGet && tc.headers != nil {
					wantAsked = 1
				}
				if got.status != tc.status || len(authz.asked) != wantAsked {
					t.Fatalf("status=%d permissions=%v", got.status, authz.asked)
				}
				if wantAsked > 0 {
					want := rbac.ContentRead
					if method == http.MethodPut {
						want = rbac.ContentUpdate
					}
					if authz.asked[0] != want {
						t.Fatal(authz.asked)
					}
				}
			})
		}
	}
}

func TestManagedBodyResponseContracts(t *testing.T) {
	body := `<p>media://` + existingID + `</p>`
	repo := &memoryRepo{items: []content.Content{{ID: existingID, Slug: "managed", Body: body}}}
	router := newRouter(repo)
	response := do(router, http.MethodGet, "/api/v1/contents/"+existingID, "", readHeaders)
	var admin struct {
		Data map[string]any `json:"data"`
	}
	response.decode(t, &admin)
	if response.status != 200 || len(admin.Data) != 9 || admin.Data["body"] != body {
		t.Fatal(response)
	}
	entry := publicEntry(1)
	entry.Body = body
	public := newPublicRouter(&publicFake{items: []content.Content{entry}}, nil)
	response = do(public, http.MethodGet, publicBase+"/"+entry.Slug, "", nil)
	var published struct {
		Data map[string]any `json:"data"`
	}
	response.decode(t, &published)
	if response.status != 200 || len(published.Data) != 5 || published.Data["body"] != body {
		t.Fatal(response)
	}
}
