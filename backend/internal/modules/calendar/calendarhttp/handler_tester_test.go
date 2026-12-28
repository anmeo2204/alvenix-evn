package calendarhttp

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
	"golang-core/backend/internal/platform/httpapi"
)

type testerService struct {
	*fakeService
	actors []string
}

func (s *testerService) Publish(_ context.Context, _, _ int, userID string) error {
	s.actors = append(s.actors, "publish:"+userID)
	return nil
}
func (s *testerService) Lock(_ context.Context, _, _ int, userID string) error {
	s.actors = append(s.actors, "lock:"+userID)
	return nil
}

type testerAuthz struct{}

func (testerAuthz) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	return true, nil
}

func testerRouter(s *testerService, csrf gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "route-user-42"}}))
		c.Next()
	}
	New(s, auth, csrf, testerAuthz{}).Register(r.Group("/api/v1"))
	return r
}

func TestTesterCalendarWriteRoutesUseCSRFAndActor(t *testing.T) {
	s := &testerService{fakeService: &fakeService{}}
	csrf := func(c *gin.Context) {
		if c.GetHeader("X-CSRF-Test") != "ok" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
	r := testerRouter(s, csrf)
	for _, path := range []string{
		"/api/v1/calendar/months/2026/10/publish",
		"/api/v1/calendar/months/2026/10/lock",
		"/api/v1/calendar/months/2026/10/reopen",
	} {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(http.MethodPost, path, nil)
		r.ServeHTTP(w, q)
		if w.Code != http.StatusForbidden {
			t.Errorf("POST %s without CSRF status=%d", path, w.Code)
		}
		w = httptest.NewRecorder()
		q = httptest.NewRequest(http.MethodPost, path, nil)
		q.Header.Set("X-CSRF-Test", "ok")
		r.ServeHTTP(w, q)
		if w.Code != http.StatusOK {
			t.Errorf("POST %s with CSRF status=%d body=%s", path, w.Code, w.Body.String())
		}
	}
	if got := strings.Join(s.actors, ","); got != "publish:route-user-42,lock:route-user-42" {
		t.Fatalf("write route actors=%q", got)
	}
}

func TestTesterCalendarRejectsOversizedHolidayBody(t *testing.T) {
	s := &testerService{fakeService: &fakeService{}}
	r := testerRouter(s, func(c *gin.Context) { c.Next() })
	w := httptest.NewRecorder()
	q := httptest.NewRequest(http.MethodPost, "/api/v1/calendar/holidays", strings.NewReader(`{"day":"2026-10-01T00:00:00Z","label":"`+strings.Repeat("x", (1<<20)+1)+`"}`))
	q.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, q)
	if w.Code != http.StatusBadRequest && w.Code != http.StatusRequestEntityTooLarge && w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("oversized body status=%d", w.Code)
	}
}
