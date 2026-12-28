package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"golang-core/backend/internal/modules/rbac"
)

func TestMeEffectivePermissionsRouterContract(t *testing.T) {
	f := newAuthTestFixture(t)
	cookie, csrf := f.login(t)
	for _, permissions := range [][]rbac.Permission{{rbac.RolesRead, rbac.ContentRead, rbac.ContentRead}, {}} {
		f.checker.roles = []authTestRole{{Permissions: permissions}}
		response := f.do(http.MethodGet, "/api/v1/auth/me", "", cookie, nil)
		requireAuthTestStatus(t, response, 200)
		var envelope struct{ Data map[string]json.RawMessage }
		if json.Unmarshal(response.Body.Bytes(), &envelope) != nil || len(envelope.Data) != 4 || string(envelope.Data["is_developer"]) != "false" {
			t.Fatal("me envelope changed")
		}
		var got []string
		if json.Unmarshal(envelope.Data["permissions"], &got) != nil || got == nil {
			t.Fatal("expected permission array")
		}
		want := []string{}
		if len(permissions) > 0 {
			want = []string{"content.read", "roles.read"}
		}
		if !slices.Equal(got, want) || string(envelope.Data["csrf_token"]) != `"`+csrf+`"` || envelope.Data["user"] == nil {
			t.Fatal("me contract mismatch")
		}
		if response.Header().Get("Cache-Control") != "no-store" || len(response.Result().Cookies()) != 0 {
			t.Fatal("me header contract changed")
		}
	}
	response := f.do(http.MethodPost, "/api/v1/auth/logout", "", cookie, map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": csrf})
	requireAuthTestStatus(t, response, 204)
	requireAuthTestStatus(t, f.do(http.MethodGet, "/api/v1/auth/me", "", cookie, nil), 401)
}
