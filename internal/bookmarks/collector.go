package bookmarks

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
)

type Repository interface {
	SaveBookmarkObservations(context.Context, []Point) error
}
type collectorState struct {
	point  Point
	active bool
}

// Collector never restores evidence from disk or performs I/O on the actor path.
// A playback segment gets one mutable point; earlier segments support recovery.
type Collector struct {
	mu     sync.Mutex
	writer sync.Mutex
	repo   Repository
	logger *slog.Logger
	epoch  string
	serial uint64
	states map[string]collectorState
	dirty  map[string]Point
}

func NewCollector(repo Repository, logger *slog.Logger, epoch string) *Collector {
	return &Collector{repo: repo, logger: logger, epoch: epoch, states: make(map[string]collectorState), dirty: make(map[string]Point)}
}

func (s *Collector) Update(status string, fleet []actor.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool)
	if status == "ready" && len(s.dirty) < 8192 {
		for _, v := range fleet {
			seen[v.Player.ID] = true
			s.observe(v)
		}
	}
	for id, state := range s.states {
		if !seen[id] {
			state.active = false
			s.states[id] = state
		}
	}
}

func (s *Collector) observe(v actor.Snapshot) {
	state := s.states[v.Player.ID]
	if !ValidObservation(v) {
		state.active = false
		s.states[v.Player.ID] = state
		return
	}
	if v.PositionObservedAt <= state.point.ObservedAt {
		return
	}
	if v.Playback == "paused" && *v.Position == 0 && state.point.Position > 0 {
		return
	}
	rewind := state.point.ChapterKey == v.ChapterKey && state.point.TrackKey == v.TrackKey && *v.Position < state.point.Position
	gap := v.PositionObservedAt-state.point.ObservedAt >= actor.FreshFor.Milliseconds()
	if !state.active || state.point.CardID != v.CardID || changedTrack(state.point, v) || rewind || gap {
		s.serial++
		state.point.ID = fmt.Sprintf("%s-%020d", s.epoch, s.serial)
	}
	state.point = observedPoint(v, state.point)
	state.active = true
	s.states[v.Player.ID] = state
	s.dirty[state.point.ID] = state.point
}

func observedPoint(v actor.Snapshot, previous Point) Point {
	point := Point{ID: previous.ID, CardID: v.CardID, PlayerID: v.Player.ID, ChapterKey: v.ChapterKey, TrackKey: v.TrackKey,
		ChapterTitle: v.ChapterTitle, TrackTitle: v.TrackTitle, Position: *v.Position, ObservedAt: v.PositionObservedAt}
	if previous.CardID == v.CardID && !changedTrack(previous, v) {
		if point.ChapterTitle == "" {
			point.ChapterTitle = previous.ChapterTitle
		}
		if point.TrackTitle == "" {
			point.TrackTitle = previous.TrackTitle
		}
	}
	return point
}

func changedTrack(point Point, v actor.Snapshot) bool {
	return point.ChapterKey != v.ChapterKey || point.TrackKey != v.TrackKey
}

func (s *Collector) Flush(ctx context.Context) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	s.mu.Lock()
	points := make([]Point, 0, len(s.dirty))
	for _, p := range s.dirty {
		points = append(points, p)
	}
	s.mu.Unlock()
	if len(points) == 0 {
		return ctx.Err()
	}
	if err := s.repo.SaveBookmarkObservations(ctx, points); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range points {
		if s.dirty[p.ID] == p {
			delete(s.dirty, p.ID)
		}
	}
	return nil
}

func (s *Collector) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.logger.ErrorContext(ctx, "bookmark collector panicked", "stack", string(debug.Stack()))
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
			ctx := reqid.Job(ctx, "bookmarks")
			err := s.Flush(ctx)
			if err != nil && !failed && ctx.Err() == nil {
				s.logger.ErrorContext(ctx, "card positions could not be saved; retrying")
			}
			failed = err != nil
		}
	}
}
