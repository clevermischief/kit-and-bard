package history

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
)

type memoryRepository struct {
	entries map[string]Entry
	fail    bool
}

func (m *memoryRepository) HistoryHeads(context.Context) ([]Entry, error) {
	var rows []Entry
	for _, e := range m.entries {
		rows = append(rows, e)
	}
	return rows, nil
}
func (m *memoryRepository) SaveHistory(_ context.Context, rows []Entry, _ int64) error {
	if m.fail {
		return errors.New("disk unavailable")
	}
	for _, e := range rows {
		m.entries[e.ID] = e
	}
	return nil
}

func TestDurableRetryAndRestartDoNotJoinPlays(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry), fail: true}
	now := func() time.Time { return time.UnixMilli(1100000) }
	s, err := New(t.Context(), repo, "one", slog.New(slog.DiscardHandler), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	s.Update("ready", []actor.Snapshot{report(1000000)})
	s.Update("ready", []actor.Snapshot{report(1010000)})
	if err := s.Flush(t.Context()); err == nil {
		t.Fatal("failed save succeeded")
	}
	repo.fail = false
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.entries) != 1 {
		t.Fatal(repo.entries)
	}
	restarted, err := New(t.Context(), repo, "two", slog.New(slog.DiscardHandler), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	restarted.Update("ready", []actor.Snapshot{report(1120000)})
	if err := restarted.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The restart starts a new play and records nothing for the time it did not see.
	if len(repo.entries) != 2 {
		t.Fatal(repo.entries)
	}
}

func TestUnavailableFleetClosesEveryPlayer(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	s, err := New(t.Context(), repo, "one", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.UnixMilli(1050000) }})
	if err != nil {
		t.Fatal(err)
	}
	s.Update("ready", []actor.Snapshot{report(1000000)})
	s.Update("needs_sign_in", nil)
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.entries) != 1 {
		t.Fatal("recorded the outage", repo.entries)
	}
	s.Update("ready", []actor.Snapshot{report(1100000)})
	if err := s.Flush(t.Context()); err != nil || len(repo.entries) != 2 {
		t.Fatal("the play continued across the outage", repo.entries, err)
	}
}

func TestFailedBackgroundSaveNamesItsRound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &memoryRepository{entries: make(map[string]Entry), fail: true}
		var logs bytes.Buffer
		logger := slog.New(reqid.NewHandler(slog.NewJSONHandler(&logs, nil)))
		s, err := New(t.Context(), repo, "one", logger, Options{Now: func() time.Time { return time.UnixMilli(1100000) }})
		if err != nil {
			t.Fatal(err)
		}
		s.Update("ready", []actor.Snapshot{report(1000000)})
		s.Update("ready", []actor.Snapshot{report(1010000)})
		ctx, stop := context.WithCancel(t.Context())
		go s.Run(ctx)
		time.Sleep(3 * time.Second) // Fake time: one round of the two-second ticker.
		stop()
		synctest.Wait()
		out := logs.String()
		if !strings.Contains(out, "listening history could not be saved") || !strings.Contains(out, `"job":"history","job_id":"`) {
			t.Fatalf("failed round = %s", out)
		}
	})
}
