package history

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
)

type Repository interface {
	HistoryHeads(context.Context) ([]Entry, error)
	SaveHistory(context.Context, []Entry, int64) error
}

// Service buffers bounded immutable changes; MQTT publication never waits on disk.
// A process epoch prevents a restart from extending an earlier play.
type Service struct {
	mu          sync.Mutex
	writer      sync.Mutex
	states      map[string]playerState
	dirty       map[string]Entry
	sends       map[string]PlaySend
	claims      map[string]heardClaim // jukebox plays' children, by play ID
	recording   map[string]recordingPolicy
	repository  Repository
	epoch       string
	serial      uint64
	logger      *slog.Logger
	now         func() time.Time
	retention   time.Duration
	nextPrune   time.Time
	policyStore RetentionStore
	policy      RetentionPolicy
}

type Options struct {
	Now            func() time.Time
	RetentionDays  int
	RetentionStore RetentionStore
}

func New(ctx context.Context, repo Repository, epoch string, logger *slog.Logger, opts Options) (*Service, error) {
	now := opts.Now
	days := opts.RetentionDays
	if days == 0 {
		days = 365
	}
	if repo == nil || logger == nil || now == nil || epoch == "" || days < 1 || days > 3650 {
		return nil, errors.New("invalid history collector options")
	}
	heads, err := repo.HistoryHeads(ctx)
	if err != nil {
		return nil, err
	}
	s := &Service{repository: repo, epoch: epoch, logger: logger, now: now, retention: time.Duration(days) * 24 * time.Hour,
		states: make(map[string]playerState), dirty: make(map[string]Entry), sends: make(map[string]PlaySend), claims: make(map[string]heardClaim), recording: make(map[string]recordingPolicy)}
	if err := s.loadRetention(ctx, opts.RetentionStore, days); err != nil {
		return nil, err
	}
	for _, head := range heads {
		s.states[head.PlayerID] = missing(playerState{last: head.EndedAt})
	}
	return s, nil
}

func (s *Service) Update(status string, snapshots []actor.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.dirty) >= 8192 {
		// Fail closed while storage is unavailable; recovery must start new plays.
		for id, state := range s.states {
			state.gap, state.playing = true, false
			s.states[id] = state
		}
		return
	}
	seen := make(map[string]bool)
	if status == "ready" {
		for _, v := range snapshots {
			seen[v.Player.ID] = true
			policy := s.recording[v.Player.ID]
			if policy.paused || v.PlaybackObservedAt <= policy.after && policy.after != 0 {
				continue
			}
			s.serial++
			next, changes := advance(s.states[v.Player.ID], v, fmt.Sprintf("%s-%020d", s.epoch, s.serial))
			s.queueChanges(v.Player.ID, next, changes)
		}
	}
	for id, state := range s.states {
		if !seen[id] {
			s.states[id] = missing(state)
		}
	}
}

func (s *Service) Flush(ctx context.Context) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	s.mu.Lock()
	entries := make([]Entry, 0, len(s.dirty))
	for _, entry := range s.dirty {
		entries = append(entries, entry)
	}
	sends := make([]PlaySend, 0, len(s.sends))
	for _, send := range s.sends {
		sends = append(sends, send)
	}
	s.mu.Unlock()
	now := s.now()
	var cutoff int64
	if !now.Before(s.nextPrune) {
		cutoff = now.Add(-s.retention).UnixMilli()
	}
	if len(entries) == 0 && len(sends) == 0 && cutoff == 0 {
		return nil
	}
	if err := s.saveActivity(ctx, entries, sends, cutoff); err != nil {
		return err
	}
	if err := s.saveClaims(ctx, entries, now); err != nil {
		return err
	}
	if cutoff != 0 {
		s.nextPrune = now.Add(24 * time.Hour)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, send := range sends {
		if s.sends[send.ID] == send {
			delete(s.sends, send.ID)
		}
	}
	for _, entry := range entries {
		if s.dirty[entry.ID] == entry {
			delete(s.dirty, entry.ID)
		}
	}
	return nil
}

// Run is owned and joined by main; final Flush runs after MQTT actors stop.
func (s *Service) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.logger.ErrorContext(ctx, "history collector panicked", "stack", string(debug.Stack()))
		}
	}()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	failed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			ctx := reqid.Job(ctx, "history")
			err := s.Flush(ctx)
			if err != nil && !failed && ctx.Err() == nil {
				s.logger.ErrorContext(ctx, "listening history could not be saved; retrying")
			}
			failed = err != nil
		}
	}
}
