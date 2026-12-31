package storage

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func recordingRuntime(t *testing.T, s *Store, epoch string, now func() time.Time) (*history.Service, *players.Service) {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	collector, err := history.New(t.Context(), s, epoch, logger, history.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	preferences, err := players.New(t.Context(), players.Options{Repository: s, Logger: logger,
		Publish: func(string, []actor.Snapshot, bool) {}, RecordingChanged: collector.SetRecording})
	if err != nil {
		t.Fatal(err)
	}
	return collector, preferences
}

func TestRecordingPolicySurvivesRestartAndHiddenPlayersStillRecord(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	paused := true
	setRecordingPause(t, s, &paused)
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	s, err = Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1800000000, 0)
	collector, preferences := recordingRuntime(t, s, "restarted", func() time.Time { return at })
	view := actor.Snapshot{Player: actor.Identity{ID: "a"}, Connection: "online", Playback: "playing", CardID: "A", PlaybackObservedAt: at.UnixMilli()}
	preferences.Update("ready", []actor.Snapshot{view})
	collector.Update("ready", []actor.Snapshot{view})
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 0 {
		t.Fatal("paused startup recorded evidence", heads, err)
	}
	assertResumeHiddenRecording(t, s, collector, preferences, view)
}

func assertResumeHiddenRecording(t *testing.T, s *Store, collector *history.Service, preferences *players.Service, view actor.Snapshot) {
	t.Helper()
	at := time.UnixMilli(view.PlaybackObservedAt)
	current, err := preferences.Preferences(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	paused := false
	_, err = preferences.SavePreferences(t.Context(), players.Change{Revision: current.Revision, Players: []players.Preference{{ID: "a", Hidden: true, HistoryPaused: &paused}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int64{1000, 2000} {
		view.PlaybackObservedAt = at.UnixMilli() + offset
		collector.Update("ready", []actor.Snapshot{view})
	}
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 1 || heads[0].EndedAt-heads[0].StartedAt != 1000 {
		t.Fatal("hidden/resumed recording failed", heads, err)
	}
	page, err := reportReader(s).History(t.Context(), history.Filter{From: at.UnixMilli(), To: at.UnixMilli() + 3000})
	if err != nil || len(page.Entries) != 0 {
		t.Fatal("hidden recording exposed", page, err)
	}
}
