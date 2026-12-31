// Package daynight keeps each player's day and night settings at hand for the player tiles.
// They live in the player's config, which only the official app and the hardware
// drawer change, so the cache reads it rarely: when a player first appears, every
// RefreshEvery after that, whenever Kit & Bard reads or writes the config anyway, and when
// the limit a player reports in force has disagreed with the cached one for MismatchHold (the
// official app probably changed it). Nothing here sends a player command.
package daynight

import (
	"context"
	"errors"
	"kitandbard/internal/reqid"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Schedule is the part of a player's config the tiles show. A nil field was missing or not
// understood. Times are the player's own clock, as the official app shows them.
type Schedule struct {
	// Cached with the schedule from the same config read, exposed separately on the adult player view.
	HeadphoneVolumeLimited *bool   `json:"-"`
	DayMax                 *int    `json:"day_max"`
	NightMax               *int    `json:"night_max"`
	DayStarts              *string `json:"day_starts"`
	NightStarts            *string `json:"night_starts"`
}

// Observation is what a player's live report says now.
type Observation struct {
	PlayerID  string
	DayMode   *bool
	VolumeMax *int64
}

const (
	// RefreshEvery bounds how stale a schedule changed in the official app can get.
	RefreshEvery = 6 * time.Hour
	// RetryAfter spaces reads after a failure (no sign-in, a hidden player, a network error).
	RetryAfter = 15 * time.Minute
	// MismatchHold covers the switch between day and night: the limit in force comes with
	// events, the mode with status replies asked every five minutes, so for a few minutes
	// after the switch they can disagree without anything having changed.
	MismatchHold = 6 * time.Minute
	readTimeout  = 20 * time.Second
	maxPlayers   = 100
)

type entry struct {
	schedule      Schedule
	known         bool
	readAt        time.Time
	failedAt      time.Time
	mismatch      string // the disagreement seen now, as "day:7"; "" when none
	mismatchSince time.Time
	checked       string // a disagreement a read has already answered
	last          Observation
}

// Options wires the config read and the republish of the player list.
type Options struct {
	Read    func(context.Context, string) (Schedule, error)
	Changed func()
	Now     func() time.Time
	Logger  *slog.Logger
}

// Cache holds the latest schedule of each player in the fleet.
type Cache struct {
	opts    Options
	mu      sync.Mutex
	entries map[string]*entry
	wake    chan struct{}
}

func New(opts Options) (*Cache, error) {
	if opts.Read == nil || opts.Changed == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("daynight dependencies required")
	}
	return &Cache{opts: opts, entries: make(map[string]*entry), wake: make(chan struct{}, 1)}, nil
}

// Get returns a copy of the player's schedule, or nil before the first read.
func (c *Cache) Get(id string) *Schedule {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[id]
	if e == nil || !e.known {
		return nil
	}
	return e.schedule.clone()
}

// Observe takes the current fleet. Players that left it are forgotten.
func (c *Cache) Observe(observations []Observation) {
	now := c.opts.Now()
	c.mu.Lock()
	seen := make(map[string]bool, len(observations))
	for _, o := range observations {
		e := c.entries[o.PlayerID]
		if e == nil {
			if len(c.entries) >= maxPlayers {
				continue
			}
			e = &entry{}
			c.entries[o.PlayerID] = e
		}
		seen[o.PlayerID] = true
		e.observe(o, now)
	}
	for id := range c.entries {
		if !seen[id] {
			delete(c.entries, id)
		}
	}
	c.mu.Unlock()
	c.notify()
}

// Saved records a schedule Kit & Bard read or wrote for another reason.
func (c *Cache) Saved(id string, s Schedule) {
	if c.store(id, s) {
		c.opts.Changed()
	}
}

// Recheck reads a player's config again soon, whatever the schedule says: an adult asked the
// player for a fresh report (Check player) because the page did not match the official app.
// The actor already spaces those requests, so this cannot hammer the account.
func (c *Cache) Recheck(id string) {
	c.mu.Lock()
	e := c.entries[id]
	if e != nil {
		e.readAt, e.failedAt = time.Time{}, time.Time{}
	}
	c.mu.Unlock()
	if e != nil {
		c.notify()
	}
}

// Run reads due players one at a time until ctx ends.
func (c *Cache) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		for id := c.next(); id != "" && ctx.Err() == nil; id = c.next() {
			c.refresh(reqid.Job(ctx, "day-night"), id)
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-ticker.C:
		}
	}
}

func (c *Cache) refresh(ctx context.Context, id string) {
	bounded, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	s, err := c.opts.Read(bounded, id)
	if err == nil {
		if c.store(id, s) {
			c.opts.Changed()
		}
		return
	}
	c.mu.Lock()
	if e := c.entries[id]; e != nil {
		e.failedAt = c.opts.Now()
	}
	c.mu.Unlock()
	if ctx.Err() == nil {
		c.opts.Logger.DebugContext(ctx, "player day and night settings unavailable")
	}
}

// store reports whether the shown schedule changed.
func (c *Cache) store(id string, s Schedule) bool {
	now := c.opts.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[id]
	if e == nil {
		return false // not in the fleet (any more)
	}
	changed := !e.known || !e.schedule.equal(s)
	e.schedule, e.known, e.readAt, e.failedAt = *s.clone(), true, now, time.Time{}
	e.observe(e.last, now)
	// A disagreement still there after a fresh read is not the config (headphones can lower
	// the limit, for one): it is not read again until the live limit or mode changes.
	e.checked = e.mismatch
	return changed
}

func (c *Cache) next() string {
	now := c.opts.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make([]string, 0, len(c.entries))
	for id, e := range c.entries {
		if e.due(now) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return slices.Min(ids)
}

func (c *Cache) notify() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (e *entry) observe(o Observation, now time.Time) {
	e.last = Observation{PlayerID: o.PlayerID, DayMode: copyOf(o.DayMode), VolumeMax: copyOf(o.VolumeMax)}
	key := ""
	if e.known {
		key = disagreement(e.schedule, o)
	}
	if key != e.mismatch {
		e.mismatch, e.mismatchSince = key, now
	}
	if key == "" {
		e.checked = ""
	}
}

// due decides whether the player's config should be read now. Pure.
func (e *entry) due(now time.Time) bool {
	if !e.failedAt.IsZero() && now.Sub(e.failedAt) < RetryAfter {
		return false
	}
	if !e.known || now.Sub(e.readAt) >= RefreshEvery {
		return true
	}
	return e.mismatch != "" && e.mismatch != e.checked && now.Sub(e.mismatchSince) >= MismatchHold
}

// disagreement names a live limit that the cached schedule does not explain, or "".
func disagreement(s Schedule, o Observation) string {
	if o.DayMode == nil || o.VolumeMax == nil {
		return ""
	}
	want, mode := s.NightMax, "night"
	if *o.DayMode {
		want, mode = s.DayMax, "day"
	}
	if want != nil && int64(*want) == *o.VolumeMax {
		return ""
	}
	return mode + ":" + strconv.FormatInt(*o.VolumeMax, 10)
}

func (s Schedule) clone() *Schedule {
	return &Schedule{DayMax: copyOf(s.DayMax), NightMax: copyOf(s.NightMax), DayStarts: copyOf(s.DayStarts), NightStarts: copyOf(s.NightStarts),
		HeadphoneVolumeLimited: copyOf(s.HeadphoneVolumeLimited)}
}

func (s Schedule) equal(other Schedule) bool {
	return same(s.DayMax, other.DayMax) && same(s.NightMax, other.NightMax) && same(s.DayStarts, other.DayStarts) && same(s.NightStarts, other.NightStarts) &&
		same(s.HeadphoneVolumeLimited, other.HeadphoneVolumeLimited)
}

func copyOf[T any](value *T) *T {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func same[T comparable](a, b *T) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}
