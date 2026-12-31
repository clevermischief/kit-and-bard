package history

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type retentionMemory struct{ fail bool }

func (*retentionMemory) HistoryRetention(context.Context) (int, error) { return 0, nil }
func (m *retentionMemory) PutHistoryRetention(context.Context, int) error {
	if m.fail {
		return errors.New("storage failed")
	}
	return nil
}

func TestRetentionFailedSavePreservesPolicyAndPruneSchedule(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	s, err := New(t.Context(), repo, "policy", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.Unix(1800000000, 0) }, RetentionStore: &retentionMemory{fail: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, prune := s.Retention(), s.nextPrune
	if _, err := s.ConfigureRetention(t.Context(), RetentionChange{Days: 1, Expected: before, ConfirmShortening: true}); err == nil {
		t.Fatal("failed save succeeded")
	}
	if s.Retention() != before || s.nextPrune != prune {
		t.Fatal("failed save changed runtime")
	}
}

func TestRetentionConcurrentSavesReadsAndFlush(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	s, err := New(t.Context(), repo, "policy", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.Unix(1800000000, 0) }, RetentionStore: &retentionMemory{}})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range 25 {
				before := s.Retention()
				_, err := s.ConfigureRetention(t.Context(), RetentionChange{Days: 30, Expected: before, ConfirmShortening: true})
				if err != nil && !errors.Is(err, ErrRetentionConflict) {
					t.Error(err)
				}
				if err := s.Flush(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	workers.Wait()
}
