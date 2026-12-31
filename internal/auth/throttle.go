package auth

import (
	"sync"
	"time"
)

type bucket struct {
	count int
	until time.Time
	level int
}

// limiter caps the memory used by unauthenticated identities. Reject new keys
// when full rather than evicting an attacker's lockout early.
type limiter struct {
	mu      sync.Mutex
	entries map[string]bucket
}

func (l *limiter) allow(keys []string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, b := range l.entries {
		if now.After(b.until.Add(15 * time.Minute)) {
			delete(l.entries, key)
		}
	}
	missing := 0
	for _, key := range keys {
		b, exists := l.entries[key]
		if !exists {
			missing++
		}
		if now.Before(b.until) && b.count >= 5 {
			return false
		}
	}
	if len(l.entries)+missing > 2048 {
		return false
	}
	for _, key := range keys {
		l.entries[key] = nextBucket(l.entries[key], now)
	}
	return true
}

func nextBucket(b bucket, now time.Time) bucket {
	if !now.Before(b.until) {
		if b.count >= 5 && b.level < 4 {
			b.level++
		}
		b.count = 0
		delay := min(time.Minute*time.Duration(1<<b.level), 15*time.Minute)
		b.until = now.Add(delay)
	}
	b.count++
	return b
}
