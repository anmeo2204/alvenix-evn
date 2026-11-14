package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
	"golang-core/backend/internal/shared/requestid"
)

type failureResponse struct {
	Error struct {
		Code    string                `json:"code"`
		Message string                `json:"message"`
		Details []apperror.FieldError `json:"details"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

func contractRouter(logs *bytes.Buffer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	return NewRouter(slog.New(slog.NewJSONHandler(logs, nil)), pingFunc(func(context.Context) error { return nil }), time.Second, nil, nil)
}

func readFailure(t *testing.T, response *httptest.ResponseRecorder) failureResponse {
	t.Helper()
	var result failureResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid error JSON: %v: %s", err, response.Body.String())
	}
	if result.RequestID == "" || response.Header().Get("X-Request-ID") != result.RequestID {
		t.Fatal("missing or inconsistent request ID")
	}
	return result
}

func TestSuccessAndNoContent(t *testing.T) {
	var logs bytes.Buffer
	router := contractRouter(&logs)
	router.GET("/success", func(c *gin.Context) { httpapi.Success(c, 201, gin.H{"name": "ok"}) })
	router.DELETE("/empty", func(c *gin.Context) { httpapi.Success(c, 204, gin.H{"ignored": true}) })
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/success", 201, `{"data":{"name":"ok"}}`},
		{"DELETE", "/empty", 204, ""},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
		if response.Code != tc.status || response.Body.String() != tc.body {
			t.Fatalf("response: %d %s", response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing request ID")
		}
	}
}

func TestApplicationErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"validation", apperror.New(apperror.Validation, "", nil), 400, "VALIDATION_ERROR"},
		{"unauthorized", apperror.New(apperror.Unauthorized, "", nil), 401, "UNAUTHORIZED"},
		{"forbidden", apperror.New(apperror.Forbidden, "", nil), 403, "FORBIDDEN"},
		{"not found", apperror.New(apperror.NotFound, "", nil), 404, "NOT_FOUND"},
		{"conflict", apperror.New(apperror.Conflict, "", nil), 409, "CONFLICT"},
		{"internal", apperror.New(apperror.Internal, "secret-value", errors.New("SQL secret-value")), 500, "INTERNAL_ERROR"},
		{"unknown", errors.New("password=secret-value SQL"), 500, "INTERNAL_ERROR"},
		{"unknown kind", apperror.New(apperror.Kind("unexpected"), "secret-value", nil), 500, "INTERNAL_ERROR"},
	} {
		for _, wrap := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wrapped=%v", tc.name, wrap), func(t *testing.T) {
				var logs bytes.Buffer
				router := contractRouter(&logs)
				var contextID string
				router.GET("/error", func(c *gin.Context) {
					contextID = requestid.FromContext(c.Request.Context())
					err := tc.err
					if wrap {
						err = fmt.Errorf("private secret-value: %w", err)
					}
					httpapi.Fail(c, err)
				})
				req := httptest.NewRequest("GET", "/error", nil)
				req.Header.Set("X-Request-ID", "client-controlled-secret-value")
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				result := readFailure(t, response)
				if response.Code != tc.status || result.Error.Code != tc.code {
					t.Fatalf("response: %d %+v", response.Code, result)
				}
				if result.RequestID != contextID || contextID == "client-controlled-secret-value" {
					t.Fatal("request ID must be server generated and available in context")
				}
				if tc.status == 500 && result.Error.Message != "Internal server error" {
					t.Fatal("internal message must be generic")
				}
				if strings.Contains(response.Body.String(), "details") {
					t.Fatal("empty details must be omitted")
				}
				if strings.Contains(response.Body.String()+logs.String(), "secret-value") {
					t.Fatal("private error leaked")
				}
				var access, failures int
				for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
					var event map[string]any
					if err := json.Unmarshal([]byte(line), &event); err != nil {
						t.Fatal(err)
					}
					if event["request_id"] != contextID {
						t.Fatal("log request ID mismatch")
					}
					switch event["msg"] {
					case "HTTP request":
						access++
					case "HTTP request failed":
						failures++
					}
				}
				if access != 1 || failures != 1 {
					t.Fatalf("duplicate/missing logs: %s", logs.String())
				}
			})
		}
	}
}

type contractAddress struct {
	City string `json:"city_name" binding:"required"`
}
type contractInput struct {
	Email   string                     `json:"email" binding:"required,email"`
	Age     int                        `json:"age"`
	Address contractAddress            `json:"address"`
	Items   []contractAddress          `json:"items" binding:"dive"`
	Labels  map[string]contractAddress `json:"labels" binding:"dive"`
}

func TestJSONBinding(t *testing.T) {
	for _, tc := range []struct{ name, body, field, code string }{
		{"malformed", `{"email":`, "", ""},
		{"empty", "", "", ""},
		{"trailing", `{} {}`, "", ""},
		{"null", `null`, "", ""},
		{"wrong type", `{"age":"secret-value"}`, "age", "type"},
		{"required", `{}`, "email", "required"},
		{"email", `{"email":"secret-value"}`, "email", "email"},
		{"nested", `{"email":"a@example.com","address":{}}`, "address.city_name", "required"},
		{"slice", `{"email":"a@example.com","address":{"city_name":"ok"},"items":[{}]}`, "items.city_name", "required"},
		{"map key hidden", `{"email":"a@example.com","address":{"city_name":"ok"},"labels":{"secret-value":{}}}`, "labels.city_name", "required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			router := contractRouter(&logs)
			router.POST("/bind", func(c *gin.Context) {
				var input contractInput
				if err := httpapi.BindJSON(c, &input); err != nil {
					httpapi.Fail(c, err)
					return
				}
				httpapi.Success(c, 200, input)
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("POST", "/bind", strings.NewReader(tc.body)))
			result := readFailure(t, response)
			if response.Code != 400 || result.Error.Code != "VALIDATION_ERROR" {
				t.Fatalf("response: %d %+v", response.Code, result)
			}
			if tc.field != "" {
				found := false
				for _, detail := range result.Error.Details {
					if detail.Field == tc.field && detail.Code == tc.code {
						found = true
					}
				}
				if !found {
					t.Fatalf("missing JSON field detail %s/%s: %+v", tc.field, tc.code, result)
				}
			}
			if strings.Contains(response.Body.String()+logs.String(), "secret-value") || strings.Contains(response.Body.String(), "contractInput") {
				t.Fatal("raw binding failure leaked")
			}
		})
	}
	// A successful bind must not consume/write an error response.
	var logs bytes.Buffer
	router := contractRouter(&logs)
	router.POST("/bind", func(c *gin.Context) {
		var input contractInput
		if err := httpapi.BindJSON(c, &input); err != nil {
			httpapi.Fail(c, err)
			return
		}
		httpapi.Success(c, 200, input.Email)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/bind", strings.NewReader(`{"email":"a@example.com","address":{"city_name":"ok"}}`)))
	if response.Code != 200 || response.Body.String() != `{"data":"a@example.com"}` {
		t.Fatalf("unexpected bind response: %d %s", response.Code, response.Body.String())
	}
}

func TestRoutingFailuresAndUniqueIDs(t *testing.T) {
	var logs bytes.Buffer
	router := contractRouter(&logs)
	previous := ""
	for _, tc := range []struct {
		method, path, code string
		status             int
	}{
		{"GET", "/does-not-exist", "NOT_FOUND", 404},
		{"POST", "/api/v1/health", "METHOD_NOT_ALLOWED", 405},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
		result := readFailure(t, response)
		if response.Code != tc.status || result.Error.Code != tc.code {
			t.Fatalf("response: %d %+v", response.Code, result)
		}
		if previous == result.RequestID {
			t.Fatal("request IDs reused")
		}
		previous = result.RequestID
	}
}

func TestPanicContract(t *testing.T) {
	var logs bytes.Buffer
	router := contractRouter(&logs)
	router.GET("/panic-contract", func(c *gin.Context) { panic("password=secret-value") })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/panic-contract", nil))
	result := readFailure(t, response)
	if response.Code != 500 || result.Error.Code != "INTERNAL_ERROR" || result.Error.Message != "Internal server error" {
		t.Fatalf("response: %d %+v", response.Code, result)
	}
	if strings.Contains(response.Body.String()+logs.String(), "secret-value") {
		t.Fatal("panic leaked")
	}
	if strings.Count(logs.String(), "HTTP panic recovered") != 1 || strings.Count(logs.String(), `"msg":"HTTP request"`) != 1 {
		t.Fatal("duplicate panic logs")
	}
	if strings.Count(logs.String(), result.RequestID) != 2 {
		t.Fatal("panic/access log missing request ID")
	}
}

func TestCommittedResponseNotModified(t *testing.T) {
	for _, panicAfter := range []bool{false, true} {
		var logs bytes.Buffer
		router := contractRouter(&logs)
		router.GET("/stream", func(c *gin.Context) {
			c.String(200, "partial-content")
			if panicAfter {
				panic("secret-value")
			}
			httpapi.Fail(c, errors.New("secret-value"))
		})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "/stream", nil))
		if response.Code != 200 || response.Body.String() != "partial-content" {
			t.Fatalf("committed response corrupted: %d %s", response.Code, response.Body.String())
		}
	}
}

type hijackRecorder struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

func (w *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, bufio.NewReadWriter(bufio.NewReader(w.conn), bufio.NewWriter(w.conn)), nil
}

func TestHijackedResponseNotModified(t *testing.T) {
	for _, panicAfter := range []bool{false, true} {
		var logs bytes.Buffer
		router := contractRouter(&logs)
		a, b := net.Pipe()
		router.GET("/hijack", func(c *gin.Context) {
			conn, _, err := c.Writer.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if panicAfter {
				panic("secret-value")
			}
			httpapi.Fail(c, errors.New("secret-value"))
		})
		response := &hijackRecorder{httptest.NewRecorder(), a}
		router.ServeHTTP(response, httptest.NewRequest("GET", "/hijack", nil))
		b.Close()
		if response.Body.Len() != 0 || response.Header().Get("Content-Type") != "" {
			t.Fatal("JSON written after hijack")
		}
	}
}

func TestFlushedHeadersNotModified(t *testing.T) {
	var logs bytes.Buffer
	router := contractRouter(&logs)
	router.GET("/flush", func(c *gin.Context) {
		c.Status(202)
		c.Writer.Flush()
		panic("secret-value")
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/flush", nil))
	if response.Code != 202 || response.Body.Len() != 0 {
		t.Fatalf("flushed response corrupted: %d %s", response.Code, response.Body.String())
	}
}

func TestPublicApplicationError(t *testing.T) {
	var logs bytes.Buffer
	router := contractRouter(&logs)
	router.GET("/field-error", func(c *gin.Context) {
		err := apperror.New(apperror.Validation, "Check input fields", errors.New("secret-value"))
		err.Fields = []apperror.FieldError{{Field: "email", Code: "required"}}
		httpapi.Fail(c, fmt.Errorf("service secret-value: %w", err))
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/field-error", nil))
	result := readFailure(t, response)
	if response.Code != 400 || result.Error.Message != "Check input fields" || len(result.Error.Details) != 1 || result.Error.Details[0].Field != "email" {
		t.Fatalf("unexpected response: %+v", result)
	}
	if strings.Contains(response.Body.String()+logs.String(), "secret-value") {
		t.Fatal("cause leaked")
	}
}
