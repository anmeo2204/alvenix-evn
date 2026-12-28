package staffhttp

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
	"golang-core/backend/internal/modules/staff"
	"golang-core/backend/internal/platform/httpapi"
)

type testerAuthz struct{}

func (testerAuthz) HasPermission(context.Context, string, rbac.Permission) (bool, error) {
	return true, nil
}

type testerRepository struct{ staff.Repository }

func (testerRepository) Create(context.Context, staff.Employee) (staff.Employee, error) {
	return staff.Employee{}, nil
}

func TestTesterCreateRejectsBodyOverLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	New(staff.NewService(testerRepository{}), func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "u"}}))
		c.Next()
	}, func(c *gin.Context) { c.Next() }, testerAuthz{}).Register(r.Group("/api/v1"))

	body := `{"hr_code":"x","full_name":"X","short_name":"x","padding":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/staff/employees", strings.NewReader(body)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
}
