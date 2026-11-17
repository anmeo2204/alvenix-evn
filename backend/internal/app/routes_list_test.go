package app

import (
	"slices"
	"testing"
)

// TestProductionRouteList pins the full route list wired the way cmd/api does.
// A new route (for example a bootstrap or RBAC endpoint) must be added here on
// purpose, in its own card.
func TestProductionRouteList(t *testing.T) {
	var got []string
	for _, route := range newAuthTestFixture(t).router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	slices.Sort(got)
	want := []string{
		"DELETE /api/v1/contents/:id",
		"GET /api/v1/auth/me",
		"GET /api/v1/contents",
		"GET /api/v1/contents/:id",
		"GET /api/v1/health",
		"GET /api/v1/ready",
		"PATCH /api/v1/contents/:id",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/logout",
		"POST /api/v1/contents",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("route list changed:\n got %q\nwant %q", got, want)
	}
}
