package app

import (
	"slices"
	"testing"
)

// TestProductionRouteList pins the full route list wired the way cmd/api does.
// A new route (for example a bootstrap endpoint) must be added here on
// purpose, in its own card.
func TestProductionRouteList(t *testing.T) {
	var got []string
	for _, route := range newMgmtFixture(t, nil).router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	slices.Sort(got)
	want := []string{
		"DELETE /api/v1/auth/me/avatar",
		"DELETE /api/v1/contents/:id",
		"DELETE /api/v1/contents/:id/purge",
		"DELETE /api/v1/roles/:id",
		"GET /api/v1/auth/me",
		"GET /api/v1/contents",
		"GET /api/v1/contents/:id",
		"GET /api/v1/contents/:id/media",
		"GET /api/v1/contents/deleted",
		"GET /api/v1/health",
		"GET /api/v1/permissions",
		"GET /api/v1/ready",
		"GET /api/v1/roles",
		"GET /api/v1/users/:id/avatar",
		"GET /api/v1/users/:id/roles",
		"PATCH /api/v1/auth/me",
		"PATCH /api/v1/contents/:id",
		"PATCH /api/v1/roles/:id",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/logout", "POST /api/v1/auth/password",
		"POST /api/v1/contents",
		"POST /api/v1/contents/:id/archive",
		"POST /api/v1/contents/:id/cancel-schedule",
		"POST /api/v1/contents/:id/publish",
		"POST /api/v1/contents/:id/restore",
		"POST /api/v1/contents/:id/schedule",
		"POST /api/v1/contents/:id/undelete",
		"POST /api/v1/contents/:id/unpublish",
		"POST /api/v1/roles",
		"PUT /api/v1/auth/me/avatar",
		"PUT /api/v1/contents/:id/media",
		"PUT /api/v1/roles/:id/permissions",
		"PUT /api/v1/users/:id/roles",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("route list changed:\n got %q\nwant %q", got, want)
	}
}
