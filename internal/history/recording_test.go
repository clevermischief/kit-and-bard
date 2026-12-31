package history

import (
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
)

func TestRecordingPauseDropsBufferedRowsAndResumesOnlyFreshReports(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	at := time.UnixMilli(1000000)
	s, err := New(t.Context(), repo, "pause", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	s.SetRecording([]players.Record{{ID: "p"}})
	v := report(1000000)
	v.Player.ID = "p"
	s.Update("ready", []actor.Snapshot{v})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	v.PlaybackObservedAt += 1000
	s.Update("ready", []actor.Snapshot{v})
	at = at.Add(2 * time.Second)
	s.SetRecording([]players.Record{{ID: "p", HistoryPaused: true, HistoryRevision: 1}})
	v.PlaybackObservedAt += 1000
	s.Update("ready", []actor.Snapshot{v})
	s.Update("unavailable", nil)
	if err := s.Flush(t.Context()); err != nil || len(repo.entries) != 1 {
		t.Fatal(repo.entries, err)
	}
	for _, e := range repo.entries {
		if e.EndedAt != 1000000 {
			t.Fatal("buffered observation crossed pause", e)
		}
	}
	at = at.Add(time.Minute)
	s.SetRecording([]players.Record{{ID: "p", HistoryRevision: 2}})
	s.Update("ready", []actor.Snapshot{v}) // Cached pre-resume report is ignored.
	if len(s.dirty) != 0 {
		t.Fatal(s.dirty)
	}
	v.PlaybackObservedAt = at.UnixMilli() + 1000
	s.Update("ready", []actor.Snapshot{v})
	v.PlaybackObservedAt += 1000
	s.Update("ready", []actor.Snapshot{v})
	if err := s.Flush(t.Context()); err != nil || len(repo.entries) != 2 {
		t.Fatal(repo.entries, err)
	}
	for _, e := range repo.entries {
		if e.RecordingRevision == 2 && (e.EndedAt-e.StartedAt != 1000) {
			t.Fatal("paused time counted", e)
		}
	}
}

func TestRestartWithPausedPlayerCannotWriteRestartGaps(t *testing.T) {
	repo := &memoryRepository{entries: map[string]Entry{"old": {ID: "old", PlayerID: "p", StartedAt: 1000, EndedAt: 2000}}}
	s, err := New(t.Context(), repo, "restart", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.UnixMilli(3000) }})
	if err != nil {
		t.Fatal(err)
	}
	s.SetRecording([]players.Record{{ID: "p", HistoryPaused: true, HistoryRevision: 1}})
	s.Update("unavailable", nil)
	if err := s.Flush(t.Context()); err != nil || len(repo.entries) != 1 {
		t.Fatal(repo.entries, err)
	}
}
