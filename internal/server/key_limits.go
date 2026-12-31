package server

import (
	"sync"
	"time"
)

// Key limits: an address that keeps presenting wrong secrets waits a minute, and
// each key sends at most two commands a second with a short burst, so a child pressing
// a button over and over cannot flood a player.
const (
	keyFailureLimit  = 20
	keyFailureWindow = time.Minute
	keyCommandBurst  = 6.0
	keyCommandRate   = 2.0 // per second
	keyLimiterSize   = 4096
)

type keyLimiter struct {
	mu       sync.Mutex
	failures map[string]failureCount
	buckets  map[int64]commandBucket
	// viewers counts each key's open pages and dashboards: its open event streams.
	viewers map[int64]int
}

// watching counts one more open stream for a key; the returned stop counts it out.
func (l *keyLimiter) watching(id int64) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.viewers[id]++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.viewers[id]--; l.viewers[id] <= 0 {
			delete(l.viewers, id)
		}
	}
}

// watchers is how many streams a key has open now.
func (l *keyLimiter) watchers(id int64) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.viewers[id]
}

type failureCount struct {
	since time.Time
	count int
}

type commandBucket struct {
	tokens float64
	at     time.Time
}

func newKeyLimiter() *keyLimiter {
	return &keyLimiter{failures: map[string]failureCount{}, buckets: map[int64]commandBucket{}, viewers: map[int64]int{}}
}

func (l *keyLimiter) attemptAllowed(address string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, ok := l.failures[address]
	if !ok || now.Sub(f.since) >= keyFailureWindow {
		return true
	}
	return f.count < keyFailureLimit
}

func (l *keyLimiter) failed(address string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.failures) >= keyLimiterSize {
		for key, f := range l.failures {
			if now.Sub(f.since) >= keyFailureWindow {
				delete(l.failures, key)
			}
		}
	}
	f, ok := l.failures[address]
	if !ok || now.Sub(f.since) >= keyFailureWindow {
		f = failureCount{since: now}
	}
	f.count++
	if ok || len(l.failures) < keyLimiterSize {
		l.failures[address] = f
	}
}

func (l *keyLimiter) commandAllowed(id int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[id]
	if !ok {
		b = commandBucket{tokens: keyCommandBurst, at: now}
	}
	if elapsed := now.Sub(b.at).Seconds(); elapsed > 0 {
		b.tokens = min(keyCommandBurst, b.tokens+elapsed*keyCommandRate)
	}
	b.at = now
	if b.tokens < 1 {
		l.buckets[id] = b
		return false
	}
	b.tokens--
	l.buckets[id] = b
	return true
}
