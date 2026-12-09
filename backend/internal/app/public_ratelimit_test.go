package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// echoRegistrar mounts the public paths plus an unlimited probe path.
type echoRegistrar struct{}

func (echoRegistrar) Register(api *gin.RouterGroup) {
	ok := func(c *gin.Context) { c.JSON(200, gin.H{"ip": c.ClientIP()}) }
	api.GET("/public/contents", ok)
	api.GET("/public/contents/:slug", ok)
	api.GET("/public/media/:id/file", ok)
	api.GET("/public/media/:id/variants/:variant", ok)
	api.GET("/other", ok)
	api.POST("/other", ok)
}

type pingOK struct{}

func (pingOK) Ping(context.Context) error { return nil }

func limitedRouter(opts Options) *gin.Engine {
	return NewRouterWithOptions(opts, slog.New(slog.NewTextHandler(io.Discard, nil)), pingOK{}, time.Second, nil, nil, echoRegistrar{})
}

func hit(r http.Handler, method, path, remote, xff string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remote + ":4000"
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPublicRoutesAreThrottled(t *testing.T) {
	for _, path := range []string{
		"/api/v1/public/contents", "/api/v1/public/contents/a-slug",
		"/api/v1/public/media/m1/file", "/api/v1/public/media/m1/variants/thumb",
	} {
		t.Run(path, func(t *testing.T) {
			r := limitedRouter(Options{PublicRateLimit: 2})
			for i := 0; i < 2; i++ {
				if w := hit(r, "GET", path, "192.0.2.1", ""); w.Code != 200 {
					t.Fatalf("request %d: %d", i, w.Code)
				}
			}
			w := hit(r, "GET", path, "192.0.2.1", "")
			if w.Code != 429 {
				t.Fatalf("status %d, want 429", w.Code)
			}
			var body struct {
				Error struct{ Code, Message string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error.Code != "RATE_LIMITED" || body.Error.Message != "Too many requests" {
				t.Fatalf("body %s", w.Body)
			}
			if w.Header().Get("Retry-After") == "" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("headers %v", w.Header())
			}
			if hit(r, "GET", path, "192.0.2.9", "").Code != 200 {
				t.Fatal("other IP must have its own budget")
			}
		})
	}
}

func TestPublicRateLimitScope(t *testing.T) {
	r := limitedRouter(Options{PublicRateLimit: 1})
	for i := 0; i < 5; i++ {
		for _, path := range []string{"/api/v1/health", "/api/v1/ready", "/api/v1/other"} {
			if w := hit(r, "GET", path, "192.0.2.1", ""); w.Code != 200 {
				t.Fatalf("%s limited: %d", path, w.Code)
			}
		}
	}
	// 405 on public paths is untouched and not counted.
	for i := 0; i < 3; i++ {
		if w := hit(r, "POST", "/api/v1/public/contents", "192.0.2.1", ""); w.Code != 405 {
			t.Fatalf("POST status %d, want 405", w.Code)
		}
	}
	if w := hit(r, "GET", "/api/v1/public/contents", "192.0.2.1", ""); w.Code != 200 {
		t.Fatalf("405s must not consume the budget: %d", w.Code)
	}
	if w := hit(r, "HEAD", "/api/v1/public/contents", "192.0.2.1", ""); w.Code != 429 {
		t.Fatalf("HEAD must count: %d", w.Code)
	}
}

func TestPublicRateLimitZeroDisables(t *testing.T) {
	r := limitedRouter(Options{})
	for i := 0; i < 300; i++ {
		if w := hit(r, "GET", "/api/v1/public/contents", "192.0.2.1", ""); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
}

func clientIP(t *testing.T, r http.Handler, remote, xff string) string {
	t.Helper()
	w := hit(r, "GET", "/api/v1/other", remote, xff)
	var body struct{ IP string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.IP
}

func TestTrustedProxies(t *testing.T) {
	none := limitedRouter(Options{})
	if got := clientIP(t, none, "10.0.0.5", "203.0.113.7"); got != "10.0.0.5" {
		t.Fatalf("no trusted proxy: got %s", got)
	}
	trusted := limitedRouter(Options{TrustedProxies: []string{"10.0.0.0/8"}})
	if got := clientIP(t, trusted, "10.0.0.5", "203.0.113.7"); got != "203.0.113.7" {
		t.Fatalf("trusted proxy: got %s", got)
	}
	if got := clientIP(t, trusted, "198.51.100.1", "203.0.113.7"); got != "198.51.100.1" {
		t.Fatalf("untrusted source forged XFF: got %s", got)
	}
	if got := clientIP(t, trusted, "10.0.0.5", "203.0.113.7, 10.0.0.9"); got != "203.0.113.7" {
		t.Fatalf("multi hop: got %s", got)
	}
	if got := clientIP(t, trusted, "10.0.0.5", "6.6.6.6, 203.0.113.7, 10.0.0.9"); got != "203.0.113.7" {
		t.Fatalf("spoofed leftmost entry: got %s", got)
	}
	// X-Real-IP is never read.
	req := httptest.NewRequest("GET", "/api/v1/other", nil)
	req.RemoteAddr = "10.0.0.5:1"
	req.Header.Set("X-Real-IP", "6.6.6.6")
	w := httptest.NewRecorder()
	trusted.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), "10.0.0.5") {
		t.Fatalf("X-Real-IP honoured: %s", w.Body)
	}
}

func TestPublicRateLimitUsesRealClientBehindProxy(t *testing.T) {
	r := limitedRouter(Options{PublicRateLimit: 1, TrustedProxies: []string{"10.0.0.0/8"}})
	if hit(r, "GET", "/api/v1/public/contents", "10.0.0.5", "203.0.113.7").Code != 200 {
		t.Fatal("first")
	}
	if hit(r, "GET", "/api/v1/public/contents", "10.0.0.5", "203.0.113.7").Code != 429 {
		t.Fatal("same real client must be limited")
	}
	if hit(r, "GET", "/api/v1/public/contents", "10.0.0.5", "203.0.113.8").Code != 200 {
		t.Fatal("different real client must not share the budget")
	}
}
