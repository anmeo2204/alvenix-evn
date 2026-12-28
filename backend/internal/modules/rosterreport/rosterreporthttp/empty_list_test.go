package rosterreporthttp

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/platform/httpapi"
)

type nilStats struct{ testService }

func (nilStats) MonthStats(context.Context, int, int) ([]rosterreport.EmployeeStats, error) {
	return nil, nil
}

func TestEmptyReturnsEmptyArrays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	New(nilStats{}, auth, testAuthz{}).Register(r.Group("/api/v1"))
	for path, keys := range map[string][]string{
		"/api/v1/rosterreport/months/2026/10/stats": {`"data":[]`},
		"/api/v1/rosterreport/years/2026/summary":   {`"employees":[]`, `"months":[]`},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		for _, k := range keys {
			if w.Code != 200 || !strings.Contains(w.Body.String(), k) {
				t.Errorf("%s status=%d want %s body=%s", path, w.Code, k, w.Body.String())
			}
		}
	}
}
