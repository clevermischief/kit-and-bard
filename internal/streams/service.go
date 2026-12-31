package streams

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

// Checked is a cached check with the time it was made.
type Checked struct {
	Result
	CheckedAt time.Time
}

type checkEntry struct {
	value   Checked
	expires time.Time
	done    chan struct{}
}

type iconEntry struct {
	data    []byte
	kind    string
	err     error // ErrIconUnavailable or ErrNotImage
	fetched time.Time
	expires time.Time
	done    chan struct{}
}

// Options wires the guarded client and the clock.
type Options struct {
	Client *http.Client
	Now    func() time.Time
}

// Service caches checks and icons in memory only. Repeated requests share one
// outbound fetch; at most four run at once.
type Service struct {
	opts   Options
	mu     sync.Mutex
	checks map[string]*checkEntry
	icons  map[string]*iconEntry
	// last keeps each address's latest result after the cache entry expires, for
	// library badges. It never triggers a fetch.
	last  map[string]Checked
	slots chan struct{}
}

const maxEntries = 512

func New(opts Options) *Service {
	return &Service{opts: opts, checks: map[string]*checkEntry{}, icons: map[string]*iconEntry{}, last: map[string]Checked{}, slots: make(chan struct{}, 4)}
}

func addressKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Check returns a recent result, or checks now. fresh skips a cached result
// older than ten seconds, so "Check again" cannot hammer a stream host.
func (s *Service) Check(ctx context.Context, raw string, fresh bool) Checked {
	key := addressKey(raw)
	s.mu.Lock()
	now := s.opts.Now()
	entry := s.checks[key]
	if entry != nil && entry.done == nil && now.Before(entry.expires) && (!fresh || now.Sub(entry.value.CheckedAt) < 10*time.Second) {
		s.mu.Unlock()
		return entry.value
	}
	if entry != nil && entry.done != nil {
		done := entry.done
		s.mu.Unlock()
		select {
		case <-done:
			return s.Check(ctx, raw, false)
		case <-ctx.Done():
			return Checked{Result: Result{Status: "down", Reason: "timeout"}, CheckedAt: s.opts.Now()}
		}
	}
	pending := &checkEntry{done: make(chan struct{})}
	prune(s.checks, func(e *checkEntry) bool { return e.done == nil && !now.Before(e.expires) })
	s.checks[key] = pending
	s.mu.Unlock()

	result := Result{Status: "down", Reason: "timeout"}
	if s.acquire(ctx) {
		result = Check(ctx, s.opts.Client, raw)
		<-s.slots
	}
	checked := Checked{Result: result, CheckedAt: s.opts.Now()}
	ttl := 5 * time.Minute
	if result.Status != "up" {
		ttl = time.Minute
	}
	s.mu.Lock()
	s.checks[key] = &checkEntry{value: checked, expires: checked.CheckedAt.Add(ttl)}
	if _, known := s.last[key]; !known && len(s.last) >= 4*maxEntries {
		clear(s.last)
	}
	s.last[key] = checked
	close(pending.done)
	s.mu.Unlock()
	return checked
}

// Last is the latest result for an address, however old, without checking.
func (s *Service) Last(raw string) (Checked, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	checked, found := s.last[addressKey(raw)]
	return checked, found
}

// Icon returns a web-address icon, fetched at most every 30 minutes per owner and
// address (2 minutes after a failure).
func (s *Service) Icon(ctx context.Context, owner, raw string) ([]byte, string, error) {
	return s.FreshIcon(ctx, owner, raw, false)
}

// FreshIcon is Icon, where fresh skips a cached icon older than ten seconds, so a parent
// who changed the image at its address sees the change without hammering its host.
func (s *Service) FreshIcon(ctx context.Context, owner, raw string, fresh bool) ([]byte, string, error) {
	key := owner + "\x00" + addressKey(raw)
	s.mu.Lock()
	now := s.opts.Now()
	entry := s.icons[key]
	if entry != nil && entry.done != nil {
		done := entry.done
		s.mu.Unlock()
		select {
		case <-done:
			return s.FreshIcon(ctx, owner, raw, false)
		case <-ctx.Done():
			return nil, "", ctx.Err()
		}
	}
	if entry != nil && now.Before(entry.expires) && (!fresh || now.Sub(entry.fetched) < 10*time.Second) {
		s.mu.Unlock()
		return entry.data, entry.kind, entry.err
	}
	pending := &iconEntry{done: make(chan struct{})}
	prune(s.icons, func(e *iconEntry) bool { return e.done == nil && !now.Before(e.expires) })
	s.icons[key] = pending
	s.mu.Unlock()

	var data []byte
	var kind string
	err := ErrIconUnavailable
	if s.acquire(ctx) {
		data, kind, err = FetchIcon(ctx, s.opts.Client, raw)
		<-s.slots
	}
	fetched := s.opts.Now()
	result := &iconEntry{data: data, kind: kind, err: err, fetched: fetched, expires: fetched.Add(30 * time.Minute)}
	if err != nil {
		result.expires = fetched.Add(2 * time.Minute)
	}
	s.mu.Lock()
	s.icons[key] = result
	close(pending.done)
	s.mu.Unlock()
	return data, kind, err
}

func (s *Service) acquire(ctx context.Context) bool {
	select {
	case s.slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// prune drops expired entries, then arbitrary settled ones, to stay bounded.
func prune[T any](entries map[string]*T, expired func(*T) bool) {
	if len(entries) < maxEntries {
		return
	}
	for key, entry := range entries {
		if expired(entry) {
			delete(entries, key)
		}
	}
	for key := range entries {
		if len(entries) < maxEntries {
			return
		}
		delete(entries, key)
	}
}

// Picture fetches a picture for Pixel Lab. Pictures are not cached: each is fetched
// once, when the parent asks, within the same four outbound fetches as everything else.
func (s *Service) Picture(ctx context.Context, raw string) ([]byte, string, error) {
	if !s.acquire(ctx) {
		return nil, "", ErrIconUnavailable
	}
	defer func() { <-s.slots }()
	return FetchPicture(ctx, s.opts.Client, raw)
}
