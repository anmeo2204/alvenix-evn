package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/shared/apperror"
)

const (
	secretMarker  = "SECRET-MARKER"
	wrapperSecret = "WRAPPER-SECRET"
)

type result struct {
	status  int
	body    map[string]any
	logs    string
	failure map[string]any
	access  map[string]any
}

func serve(t *testing.T, handler gin.HandlerFunc) result {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	router := gin.New()
	router.Use(Middleware(slog.New(slog.NewJSONHandler(&buf, nil))))
	router.GET("/items", handler)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items", nil))

	res := result{status: rec.Code, logs: buf.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		t.Fatalf("response body is not JSON: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(res.logs), "\n") {
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("log line is not JSON: %v", err)
		}
		switch event["msg"] {
		case "HTTP request failed", "HTTP panic recovered":
			if res.failure != nil {
				t.Fatal("more than one failure event")
			}
			res.failure = event
		case "HTTP request":
			res.access = event
		}
	}
	if res.failure == nil || res.access == nil {
		t.Fatalf("missing failure or access event: %s", res.logs)
	}
	return res
}

func failWith(err error) gin.HandlerFunc {
	return func(c *gin.Context) { Fail(c, err) }
}

func pgFailure(pgErr *pgconn.PgError) error {
	return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", wrapperSecret, pgErr))
}

func assertResponse(t *testing.T, res result, status int, code, message string) {
	t.Helper()
	if res.status != status {
		t.Fatalf("status = %d, want %d", res.status, status)
	}
	errBody, _ := res.body["error"].(map[string]any)
	if errBody["code"] != code || errBody["message"] != message {
		t.Fatalf("error = %v, want code %q message %q", errBody, code, message)
	}
	if id, _ := res.body["request_id"].(string); id == "" {
		t.Fatal("response has no request_id")
	}
}

func assertAbsent(t *testing.T, res result, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if _, ok := res.failure[key]; ok {
			t.Fatalf("failure event has %q: %v", key, res.failure)
		}
	}
}

func TestFailureEventDiagnostics(t *testing.T) {
	t.Run("C1 PostgreSQL error adds sqlstate, constraint and cause_type", func(t *testing.T) {
		res := serve(t, failWith(pgFailure(&pgconn.PgError{Code: "23503", ConstraintName: "contents_author_fkey"})))
		assertResponse(t, res, 500, "INTERNAL_ERROR", "Internal server error")
		want := map[string]any{
			"level": "ERROR", "route": "/items", "code": "INTERNAL_ERROR", "error_type": "*apperror.Error",
			"sqlstate": "23503", "constraint": "contents_author_fkey", "cause_type": "*pgconn.PgError",
		}
		for key, value := range want {
			if res.failure[key] != value {
				t.Fatalf("%s = %v, want %v", key, res.failure[key], value)
			}
		}
		if res.failure["request_id"] != res.body["request_id"] || res.failure["request_id"] != res.access["request_id"] {
			t.Fatal("request_id differs between response and log events")
		}
	})

	t.Run("C2 no PgError text field or wrapper text reaches the log", func(t *testing.T) {
		res := serve(t, failWith(pgFailure(&pgconn.PgError{
			Code: "23503", ConstraintName: "contents_author_fkey",
			Message: secretMarker + "-message", Detail: secretMarker + "-detail", Hint: secretMarker + "-hint",
			Where: secretMarker + "-where", InternalQuery: secretMarker + "-query",
			TableName: secretMarker + "-table", ColumnName: secretMarker + "-column",
		})))
		assertResponse(t, res, 500, "INTERNAL_ERROR", "Internal server error")
		for _, marker := range []string{secretMarker, wrapperSecret} {
			if strings.Contains(res.logs, marker) {
				t.Fatalf("log contains %q: %s", marker, res.logs)
			}
		}
		if res.failure["sqlstate"] != "23503" {
			t.Fatalf("allowed fields missing: %v", res.failure)
		}
	})

	t.Run("C3 values outside the allowed patterns are dropped", func(t *testing.T) {
		tests := []struct {
			name           string
			pgErr          pgconn.PgError
			sqlstate       bool
			constraint     bool
			absentFromLogs []string
		}{
			{"code with whitespace", pgconn.PgError{Code: "23 03", ConstraintName: "ok_fkey"}, false, true, []string{"23 03"}},
			{"code lowercase", pgconn.PgError{Code: "2350a", ConstraintName: "ok_fkey"}, false, true, []string{"2350a"}},
			{"code too long", pgconn.PgError{Code: "235030", ConstraintName: "ok_fkey"}, false, true, []string{"235030"}},
			{"code with secret", pgconn.PgError{Code: secretMarker, ConstraintName: "ok_fkey"}, false, true, []string{secretMarker}},
			{"constraint uppercase", pgconn.PgError{Code: "23503", ConstraintName: "Contents_fkey"}, true, false, []string{"Contents_fkey"}},
			{"constraint with whitespace", pgconn.PgError{Code: "23503", ConstraintName: "contents fkey"}, true, false, []string{"contents fkey"}},
			{"constraint over 63 bytes", pgconn.PgError{Code: "23503", ConstraintName: strings.Repeat("a", 64)}, true, false, []string{strings.Repeat("a", 64)}},
			{"constraint starts with digit", pgconn.PgError{Code: "23503", ConstraintName: "1_fkey"}, true, false, []string{"1_fkey"}},
			{"constraint with secret", pgconn.PgError{Code: "23503", ConstraintName: "contents_" + secretMarker}, true, false, []string{secretMarker}},
			{"constraint trailing newline", pgconn.PgError{Code: "23503", ConstraintName: "contents_fkey\n"}, true, false, []string{"contents_fkey\\n"}},
			{"empty values", pgconn.PgError{}, false, false, nil},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				res := serve(t, failWith(pgFailure(&tt.pgErr)))
				assertResponse(t, res, 500, "INTERNAL_ERROR", "Internal server error")
				if res.failure["cause_type"] != "*pgconn.PgError" {
					t.Fatalf("cause_type = %v", res.failure["cause_type"])
				}
				if _, ok := res.failure["sqlstate"]; ok != tt.sqlstate {
					t.Fatalf("sqlstate present = %v, want %v", ok, tt.sqlstate)
				}
				if _, ok := res.failure["constraint"]; ok != tt.constraint {
					t.Fatalf("constraint present = %v, want %v", ok, tt.constraint)
				}
				for _, text := range tt.absentFromLogs {
					if strings.Contains(res.logs, text) {
						t.Fatalf("log contains %q: %s", text, res.logs)
					}
				}
			})
		}
	})

	t.Run("C4 non-PostgreSQL 500s", func(t *testing.T) {
		tests := []struct {
			name      string
			err       error
			causeType string
		}{
			{"deadline exceeded", apperror.New(apperror.Internal, "", fmt.Errorf("query: %w", context.DeadlineExceeded)), "context.deadlineExceededError"},
			{"non-apperror error", errors.New(secretMarker), "*errors.errorString"},
			{"wrapped non-apperror error", fmt.Errorf("op: %w", errors.New(secretMarker)), "*errors.errorString"},
			{"no cause", apperror.New(apperror.Internal, "", nil), ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				res := serve(t, failWith(tt.err))
				assertResponse(t, res, 500, "INTERNAL_ERROR", "Internal server error")
				assertAbsent(t, res, "sqlstate", "constraint")
				causeType, ok := res.failure["cause_type"]
				if tt.causeType == "" {
					if ok {
						t.Fatalf("unexpected cause_type %v", causeType)
					}
				} else if causeType != tt.causeType {
					t.Fatalf("cause_type = %v, want %q", causeType, tt.causeType)
				}
				if strings.Contains(res.logs, secretMarker) {
					t.Fatalf("log contains error text: %s", res.logs)
				}
			})
		}
	})

	t.Run("C5 panic has no diagnostics and no panic value", func(t *testing.T) {
		res := serve(t, func(c *gin.Context) { panic(secretMarker) })
		assertResponse(t, res, 500, "INTERNAL_ERROR", "Internal server error")
		if res.failure["msg"] != "HTTP panic recovered" {
			t.Fatalf("msg = %v", res.failure["msg"])
		}
		assertAbsent(t, res, "cause_type", "sqlstate", "constraint")
		if strings.Contains(res.logs, secretMarker) {
			t.Fatalf("log contains panic value: %s", res.logs)
		}
	})

	t.Run("C6 4xx failure event has no diagnostics", func(t *testing.T) {
		err := apperror.New(apperror.Conflict, "", fmt.Errorf("%s: %w", wrapperSecret, &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}))
		res := serve(t, failWith(err))
		assertResponse(t, res, 409, "CONFLICT", "Resource conflict")
		assertAbsent(t, res, "cause_type", "sqlstate", "constraint")
		if res.failure["level"] != "WARN" || res.failure["code"] != "CONFLICT" {
			t.Fatalf("failure event changed: %v", res.failure)
		}
		if res.access["status"] != float64(409) {
			t.Fatalf("access status = %v", res.access["status"])
		}
		if strings.Contains(res.logs, wrapperSecret) || strings.Contains(res.logs, "users_email_key") {
			t.Fatalf("log leaks cause: %s", res.logs)
		}
	})
}
