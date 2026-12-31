package bookmarks

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"kitandbard/internal/actor"
)

type memoryPoints struct {
	rows map[string]Point
	fail bool
}

func (s *memoryPoints) SaveBookmarkObservations(_ context.Context, points []Point) error {
	if s.fail {
		return errors.New("disk unavailable")
	}
	for _, p := range points {
		s.rows[p.ID] = p
	}
	return nil
}
func snapshot(at, pos int64) actor.Snapshot {
	return actor.Snapshot{Player: actor.Identity{ID: "a"}, Connection: "online", Playback: "playing", CardID: "A", ChapterKey: "c", TrackKey: "t", Position: &pos, PositionObservedAt: at}
}

func TestCollectorUsesOnlyFreshPositionClocksAndRetainsRewinds(t *testing.T) {
	repo := &memoryPoints{rows: make(map[string]Point)}
	s := NewCollector(repo, slog.New(slog.DiscardHandler), "epoch")
	s.Update("ready", []actor.Snapshot{snapshot(1000, 10)})
	s.Update("ready", []actor.Snapshot{snapshot(1000, 99)}) // Projection/telemetry must not advance it.
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, p := range repo.rows {
		if p.Position != 10 {
			t.Fatal(p)
		}
	}
	s.Update("ready", []actor.Snapshot{snapshot(2000, 20)})
	s.Update("ready", []actor.Snapshot{snapshot(3000, 0)})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows) != 2 {
		t.Fatal("rewind overwrote recovery point", repo.rows)
	}
}

func TestCollectorRejectsIncompletePausedStopAlarmAndDisconnectEvidence(t *testing.T) {
	for _, kind := range []string{"unknown-position", "chapter", "track", "alarm", "stopped", "offline"} {
		t.Run(kind, func(t *testing.T) {
			repo := &memoryPoints{rows: make(map[string]Point)}
			s := NewCollector(repo, slog.New(slog.DiscardHandler), "epoch")
			v := snapshot(1000, 20)
			switch kind {
			case "unknown-position":
				v.Position = nil
			case "chapter":
				v.ChapterKey = ""
			case "track":
				v.TrackKey = ""
			case "alarm":
				v.CardPresence = "alarm"
			case "stopped":
				v.Playback = "stopped"
			case "offline":
				v.Connection = "offline"
			}
			s.Update("ready", []actor.Snapshot{v})
			if err := s.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(repo.rows) != 0 {
				t.Fatal(repo.rows)
			}
		})
	}
}

func TestCollectorRetriesAndRestartDoesNotRestorePlaybackEvidence(t *testing.T) {
	repo := &memoryPoints{rows: make(map[string]Point), fail: true}
	s := NewCollector(repo, slog.New(slog.DiscardHandler), "one")
	s.Update("ready", []actor.Snapshot{snapshot(1000, 20)})
	if err := s.Flush(t.Context()); err == nil {
		t.Fatal("failed write lost")
	}
	repo.fail = false
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	restarted := NewCollector(repo, slog.New(slog.DiscardHandler), "two")
	if err := restarted.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows) != 1 {
		t.Fatal(repo.rows)
	}
	restarted.Update("ready", []actor.Snapshot{snapshot(2000, 0)})
	if err := restarted.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows) != 2 {
		t.Fatal("restart replaced previous point", repo.rows)
	}
}

func TestPauseResetZeroDoesNotReplaceLastListenedPosition(t *testing.T) {
	repo := &memoryPoints{rows: make(map[string]Point)}
	s := NewCollector(repo, slog.New(slog.DiscardHandler), "epoch")
	s.Update("ready", []actor.Snapshot{snapshot(1000, 30)})
	paused := snapshot(2000, 0)
	paused.Playback = "paused"
	s.Update("ready", []actor.Snapshot{paused})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, p := range repo.rows {
		if p.Position != 30 {
			t.Fatal("pause/reset erased progress", p)
		}
	}
	paused = snapshot(3000, 35)
	paused.Playback = "paused"
	s.Update("ready", []actor.Snapshot{paused})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, p := range repo.rows {
		if p.Position != 35 {
			t.Fatal("reported pause position lost", p)
		}
	}
}
