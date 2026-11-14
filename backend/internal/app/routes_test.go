package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), pingFunc(func(context.Context) error { t.Fatal("liveness must not ping database"); return nil }), time.Second, nil, nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/health?token=secret-value", nil)
	request.Header.Set("Authorization", "Bearer secret-value")
	request.Header.Set("Cookie", "session=secret-value")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != `{"status":"ok"}` {
		t.Fatalf("response: %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(logs.String(), "secret-value") || strings.Count(logs.String(), "HTTP request") != 1 {
		t.Fatalf("unexpected logs: %s", logs.String())
	}
}

func TestPanicRecovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), pingFunc(func(context.Context) error { t.Fatal("liveness must not ping database"); return nil }), time.Second, nil, nil)
	router.GET("/panic", func(c *gin.Context) { panic("secret-value") })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status: %d", response.Code)
	}
	if strings.Contains(logs.String(), "secret-value") || strings.Count(logs.String(), "HTTP panic recovered") != 1 || strings.Count(logs.String(), "HTTP request") != 1 {
		t.Fatalf("unexpected logs: %s", logs.String())
	}
}

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error { return f(ctx) }

func TestReadiness(t *testing.T) {
	for _, scenario := range []string{"success", "failure", "timeout", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			var logs bytes.Buffer
			const timeout = 20 * time.Millisecond
			type contextKey struct{}
			called := false
			db := pingFunc(func(ctx context.Context) error {
				called = true
				if ctx.Value(contextKey{}) != "request" {
					t.Fatal("request context not propagated")
				}
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("missing readiness deadline")
				}
				switch scenario {
				case "failure":
					return errors.New("database secret-value")
				case "timeout", "canceled":
					<-ctx.Done()
					return ctx.Err()
				default:
					return nil
				}
			})
			router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), db, timeout, nil, nil)
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "request"))
			defer cancel()
			if scenario == "canceled" {
				cancel()
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil).WithContext(ctx)
			response := httptest.NewRecorder()
			start := time.Now()
			router.ServeHTTP(response, req)
			if !called {
				t.Fatal("database was not pinged")
			}
			wantStatus, wantBody := 503, `{"status":"not ready"}`
			if scenario == "success" {
				wantStatus, wantBody = 200, `{"status":"ready"}`
			}
			if response.Code != wantStatus || response.Body.String() != wantBody {
				t.Fatalf("response %d %s", response.Code, response.Body.String())
			}
			if scenario == "timeout" && (time.Since(start) < timeout || time.Since(start) > time.Second) {
				t.Fatal("readiness timeout not respected")
			}
			if strings.Contains(logs.String()+response.Body.String(), "secret-value") {
				t.Fatal("database error leaked")
			}
		})
	}
}
