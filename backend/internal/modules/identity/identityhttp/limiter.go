package identityhttp

import (
	"sync"
	"time"
)

type limitEntry struct {
	count   int
	expires time.Time
}
type loginLimiter struct {
	mu        sync.Mutex
	entries   map[string]limitEntry
	capacity  int
	window    time.Duration
	nextSweep time.Time
	now       func() time.Time
}

func newLimiter(capacity int, window time.Duration) *loginLimiter {
	return &loginLimiter{entries: make(map[string]limitEntry), capacity: capacity, window: window, now: time.Now}
}
func (l *loginLimiter) allow(key string, limit int) (bool, time.Duration) {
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
