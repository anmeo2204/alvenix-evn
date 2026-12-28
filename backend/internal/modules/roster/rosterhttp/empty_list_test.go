package rosterhttp

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/platform/httpapi"
)

func TestListsEmptyReturnEmptyArrays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	New(fakeService{}, auth, func(c *gin.Context) { c.Next() }, authz{allow: true}).Register(r.Group("/api/v1"))
	for path, keys := range map[string][]string{
		"/api/v1/roster/months/2026/10":           {`"assignments":[]`, `"off_days":[]`, `"shift_types":[]`},
		"/api/v1/roster/months/2026/10/validate":  {`"violations":[]`, `"warnings":[]`},
		"/api/v1/roster/swaps?year=2026&month=10": {`"items":[]`},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		for _, k := range keys {
			if w.Code != 200 || !strings.Contains(w.Body.String(), k) {
				t.Errorf("%s status=%d want %s body=%s", path, w.Code, k, w.Body.String())
			}
		}
	}
}
