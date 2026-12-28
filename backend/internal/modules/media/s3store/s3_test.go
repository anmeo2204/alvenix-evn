package s3store

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPFailuresAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bucket/slow" {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(500)
	}))
	defer server.Close()
	s := New(server.URL, "region", "bucket", "fixture", "fixture")
	if e := s.PutCreate(context.Background(), "failure", strings.NewReader("bytes"), 5); e == nil {
		t.Fatal("failed storage acknowledged")
	}
	if _, e := s.Open(context.Background(), "failure"); e == nil {
		t.Fatal("failed open acknowledged")
	}
	if _, e := s.Exists(context.Background(), "failure"); e == nil {
		t.Fatal("failed head treated as absent")
	}
	if e := s.Delete(context.Background(), "failure"); e == nil {
		t.Fatal("failed delete acknowledged")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, e := s.Open(ctx, "slow"); e == nil {
		t.Fatal("ignored cancellation")
	}
}
