package httpapi

import (
	"testing"
	"time"
)

func TestLimiterBoundAndExpiration(t *testing.T) {
	limiter := NewLimiter(2, time.Minute)
	now := time.Now()
	limiter.now = func() time.Time { return now }
	if ok, _ := limiter.Allow("one", 1); !ok {
		t.Fatal("first denied")
	}
	if ok, _ := limiter.Allow("one", 1); ok {
		t.Fatal("limit bypassed")
	}
	limiter.Allow("two", 1)
	if ok, _ := limiter.Allow("three", 1); ok || len(limiter.entries) != 2 {
		t.Fatal("capacity exceeded")
	}
	now = now.Add(time.Minute)
	if ok, _ := limiter.Allow("three", 1); !ok || len(limiter.entries) != 1 {
		t.Fatal("expired entries not swept")
	}
}
