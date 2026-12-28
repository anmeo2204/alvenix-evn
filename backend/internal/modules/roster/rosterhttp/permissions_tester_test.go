package rosterhttp

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/roster"
	"golang-core/backend/internal/platform/httpapi"
)

type testerSwapAuthorizer struct {
	seen []string
}

func (a *testerSwapAuthorizer) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	a.seen = append(a.seen, string(p))
	return true, nil
}

type testerSwapService struct {
	fakeService
	requester string
	deciders  []string
}

func (s *testerSwapService) RequestSwap(_ context.Context, _, _, _, requester string) (roster.Swap, error) {
	s.requester = requester
	return roster.Swap{}, nil
}
func (s *testerSwapService) Approve(_ context.Context, _, actor string) error {
	s.deciders = append(s.deciders, actor)
	return nil
}
func (s *testerSwapService) Reject(_ context.Context, _, actor string) error {
	s.deciders = append(s.deciders, actor)
	return nil
}
func (s *testerSwapService) Cancel(_ context.Context, _, actor string) error {
	s.deciders = append(s.deciders, actor)
	return nil
}

func TestTesterSwapRoutesPermissionCSRFAndPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		method     string
		path       string
		body       string
		permission string
		write      bool
	}{
		{"list needs read", http.MethodGet, "/api/v1/roster/swaps?year=2026&month=10", "", "roster.read", false},
		{"request needs swap", http.MethodPost, "/api/v1/roster/swaps", `{"assignment_id":"a","to_employee_id":"b","reason":"cover"}`, "roster.swap", true},
		{"approve needs approve", http.MethodPost, "/api/v1/roster/swaps/s/approve", "", "roster.approve", true},
		{"reject needs approve", http.MethodPost, "/api/v1/roster/swaps/s/reject", "", "roster.approve", true},
		{"cancel needs swap", http.MethodPost, "/api/v1/roster/swaps/s/cancel", "", "roster.swap", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &testerSwapService{}
			authorizer := &testerSwapAuthorizer{}
			csrfCalls := 0
			auth := func(c *gin.Context) {
				c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "principal-user"}}))
				c.Next()
			}
			csrf := func(c *gin.Context) { csrfCalls++; c.Next() }
			router := gin.New()
			router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
			New(service, auth, csrf, authorizer).Register(router.Group("/api/v1"))
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != http.StatusOK && !(tc.name == "request needs swap" && res.Code == http.StatusCreated) {
				t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
			}
			if len(authorizer.seen) != 1 || authorizer.seen[0] != tc.permission {
				t.Fatalf("permissions=%v, want [%s]", authorizer.seen, tc.permission)
			}
			wantCSRF := 0
			if tc.write {
				wantCSRF = 1
			}
			if csrfCalls != wantCSRF {
				t.Fatalf("CSRF calls=%d want %d", csrfCalls, wantCSRF)
			}
			if tc.name == "request needs swap" && service.requester != "principal-user" {
				t.Fatalf("requester=%q, want principal-user", service.requester)
			}
			if tc.write && tc.name != "request needs swap" && (len(service.deciders) != 1 || service.deciders[0] != "principal-user") {
				t.Fatalf("decision actors=%v, want [principal-user]", service.deciders)
			}
		})
	}
}
