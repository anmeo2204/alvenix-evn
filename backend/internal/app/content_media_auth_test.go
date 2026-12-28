package app

import (
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"testing"

	"golang-core/backend/internal/modules/content"
)

func TestContentMediaRealMiddleware(t *testing.T) {
	s := newPublishSession(t, content.StatusDraft, authTestSystemRole(t, rbactest.Admin))
	path := "/api/v1/contents/bad/media"
	headers := map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": s.token, "Content-Type": "application/json"}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		s.checker.calls = 0
		requireErrorEnvelope(t, s.do(method, path, `{"media":[]}`, nil, headers), 401, "UNAUTHORIZED")
		requireAuthorizerNotAsked(t, s.authTestFixture)
	}
	for _, headers := range []map[string]string{
		{"Origin": authTestOrigin},
		{"Origin": "https://evil.example.test", "X-CSRF-Token": s.token},
	} {
		s.checker.calls = 0
		requireErrorEnvelope(t, s.do(http.MethodPut, path, `{"media":[]}`, s.cookie, headers), 403, "FORBIDDEN")
		requireAuthorizerNotAsked(t, s.authTestFixture)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		requireErrorEnvelope(t, s.do(method, path, `{"media":[]}`, s.cookie, headers), 400, "VALIDATION_ERROR")
	}
	noRole := newPublishSession(t, content.StatusDraft)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		requireErrorEnvelope(t, noRole.do(method, path, `{"media":[]}`, noRole.cookie, map[string]string{"Origin": authTestOrigin, "X-CSRF-Token": noRole.token, "Content-Type": "application/json"}), 403, "FORBIDDEN")
	}
}
