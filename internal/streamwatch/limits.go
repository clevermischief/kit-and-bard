// Package streamwatch watches published player views for stream tracks: it applies
// per-card stream limits and records when a player was seen streaming a track.
package streamwatch

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

// SettingKey is the settings row holding every card's limit.
const SettingKey = "stream_limits"

// Bounds for a limit, in minutes.
const (
	MinMinutes = 5
	MaxMinutes = 240
	maxCards   = 1000
)

var ErrInvalidLimit = errors.New("invalid stream limit")

// Repository is the settings store.
type Repository interface {
	Setting(context.Context, string) (json.RawMessage, bool, error)
	PutSetting(context.Context, string, json.RawMessage) error
}

// Commander sends a guarded player command.
type Commander func(context.Context, string, actor.ControlRequest) error

// Observation is what the limit needs from one projected player.
type Observation struct {
	PlayerID, CardID, Revision string
	ChapterKey, TrackKey       string
	Online, Stream             bool
	// Playing is true while the player says it is playing, not paused or stopped.
	Playing        bool
	StreamingSince time.Time
	SleepActive    bool
	SleepSeconds   int64
}

type session struct {
	card     string
	started  time.Time
	lastSeen time.Time
	applied  bool
	sending  bool
}

// restartAfter ends a session whose stream stopped this long ago, so playing the card again
// later is a new session with a fresh limit.
const restartAfter = 5 * time.Minute

type LimitOptions struct {
	Repository Repository
	Commands   Commander
	Now        func() time.Time
}

// Limits applies a parent's per-card stream time limit. It is off by default and set per card:
// an explicit, labelled exception to the child's choice. When a limited card starts
// streaming, the player's own sleep timer is set once, so the player fades out and stops by
// itself even if the dashboard goes away later.
type Limits struct {
	opts     LimitOptions
	mu       sync.Mutex
	limits   map[string]int
	sessions map[string]session
}

type stored struct {
	Cards map[string]int `json:"cards"`
}

func NewLimits(ctx context.Context, opts LimitOptions) (*Limits, error) {
	if opts.Repository == nil || opts.Commands == nil || opts.Now == nil {
		return nil, errors.New("stream limits need a repository, commands and a clock")
	}
	s := &Limits{opts: opts, limits: map[string]int{}, sessions: map[string]session{}}
	raw, found, err := opts.Repository.Setting(ctx, SettingKey)
	if err != nil {
		return nil, err
	}
	if found {
		var value stored
		if json.Unmarshal(raw, &value) == nil {
			for card, minutes := range value.Cards {
				if yoto.ValidCardID(card) && minutes >= MinMinutes && minutes <= MaxMinutes && len(s.limits) < maxCards {
					s.limits[card] = minutes
				}
			}
		}
	}
	return s, nil
}

// Limit is a card's limit in minutes, or 0 when none is set.
func (s *Limits) Limit(card string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limits[card]
}

// SetLimit stores a card's limit; 0 removes it.
func (s *Limits) SetLimit(ctx context.Context, card string, minutes int) error {
	if !yoto.ValidCardID(card) || (minutes != 0 && (minutes < MinMinutes || minutes > MaxMinutes)) {
		return ErrInvalidLimit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]int, len(s.limits)+1)
	for key, value := range s.limits {
		next[key] = value
	}
	if minutes == 0 {
		delete(next, card)
	} else {
		if _, exists := next[card]; !exists && len(next) >= maxCards {
			return ErrInvalidLimit
		}
		next[card] = minutes
	}
	raw, err := json.Marshal(stored{Cards: next})
	if err != nil {
		return err
	}
	if err := s.opts.Repository.PutSetting(ctx, SettingKey, raw); err != nil {
		return err
	}
	s.limits = next
	return nil
}

// Observe tracks each player's stream session and, once per session of a limited card, sets
// the sleep timer to the time left. A shorter timer already running is left alone. A session
// lasts while the same card stays in; a pause shorter than restartAfter does not restart it.
func (s *Limits) Observe(ctx context.Context, players []Observation) {
	now := s.opts.Now()
	for _, player := range players {
		request, ok := s.plan(player, now)
		if !ok {
			continue
		}
		go s.send(context.WithoutCancel(ctx), player, request)
	}
}

func (s *Limits) plan(player Observation, now time.Time) (actor.ControlRequest, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !player.Online || !player.Stream || player.StreamingSince.IsZero() || player.CardID == "" {
		if !player.Online || player.CardID == "" || s.sessions[player.PlayerID].card != player.CardID {
			delete(s.sessions, player.PlayerID)
		}
		return actor.ControlRequest{}, false
	}
	current := s.track(player, now)
	minutes := s.limits[player.CardID]
	if minutes == 0 || current.applied || current.sending || player.Revision == "" {
		return actor.ControlRequest{}, false
	}
	left := int64(time.Duration(minutes)*time.Minute/time.Second) - int64(now.Sub(current.started)/time.Second)
	left = max(left, 60)
	if player.SleepActive && player.SleepSeconds > 0 && player.SleepSeconds <= left {
		current.applied = true
		s.sessions[player.PlayerID] = current
		return actor.ControlRequest{}, false
	}
	current.sending = true
	s.sessions[player.PlayerID] = current
	return actor.ControlRequest{Action: "sleep_timer", Revision: player.Revision, Seconds: &left}, true
}

func (s *Limits) track(player Observation, now time.Time) session {
	current, exists := s.sessions[player.PlayerID]
	if !exists || current.card != player.CardID || now.Sub(current.lastSeen) >= restartAfter {
		current = session{card: player.CardID, started: player.StreamingSince}
	}
	current.lastSeen = now
	s.sessions[player.PlayerID] = current
	return current
}

func (s *Limits) send(ctx context.Context, player Observation, request actor.ControlRequest) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := s.opts.Commands(ctx, player.PlayerID, request)
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.sessions[player.PlayerID]
	if !exists || current.card != player.CardID {
		return
	}
	// A changed revision or a busy player is retried on a later report.
	current.sending, current.applied = false, err == nil
	s.sessions[player.PlayerID] = current
}
