package calendarhttp

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/platform/httpapi"
)

type nilHolidays struct{ *fakeService }

func (nilHolidays) ListHolidays(context.Context, time.Time, time.Time) ([]calendar.Holiday, error) {
	return nil, nil
}

func TestHolidaysEmptyReturnsEmptyArray(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}
	New(nilHolidays{&fakeService{}}, auth, func(c *gin.Context) { c.Next() }, &authz{allow: true}).Register(r.Group("/api/v1"))
	w := request(r, "GET", "/api/v1/calendar/holidays?year=2026", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
