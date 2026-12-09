package httpapi

import (
	"sync"
	"time"
)

type limitEntry struct {
	count   int
	expires time.Time
}
type Limiter struct {
	mu        sync.Mutex
	entries   map[string]limitEntry
	capacity  int
	window    time.Duration
	nextSweep time.Time
	now       func() time.Time
}

// NewLimiter returns an in-memory fixed-window limiter holding at most capacity keys.
func NewLimiter(capacity int, window time.Duration) *Limiter {
	return &Limiter{entries: make(map[string]limitEntry), capacity: capacity, window: window, now: time.Now}
}

// Allow counts one hit for key and reports whether it is within limit; when
// denied it also returns how long until the window resets.
func (l *Limiter) Allow(key string, limit int) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextSweep) {
		for k, e := range l.entries {
			if !e.expires.After(now) {
				delete(l.entries, k)
			}
		}
		l.nextSweep = now.Add(30 * time.Second)
	}
	entry, exists := l.entries[key]
	if exists && !entry.expires.After(now) {
		delete(l.entries, key)
		exists = false
	}
	if !exists {
		if len(l.entries) >= l.capacity {
			return false, l.window
		}
		entry = limitEntry{expires: now.Add(l.window)}
	}
	if entry.count >= limit {
		return false, entry.expires.Sub(now)
	}
	entry.count++
	l.entries[key] = entry
	return true, 0
}
