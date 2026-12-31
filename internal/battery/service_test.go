package battery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
)

type memoryRepo struct {
	config  BatteryConfig
	samples []BatterySample
	fail    bool
}

func (r *memoryRepo) BatteryConfig(context.Context) (BatteryConfig, error) { return r.config, nil }
func (r *memoryRepo) PutBatteryConfig(_ context.Context, save PolicySave) (BatteryConfig, error) {
	if r.fail {
		return r.config, errors.New("disk failed")
	}
	r.config = save.Change.Config
	r.config.Revision++
	return r.config, nil
}
func (r *memoryRepo) SaveBattery(_ context.Context, batch Batch) error {
	if r.fail {
		return errors.New("disk failed")
	}
	r.samples = append(r.samples, batch.Samples...)
	return nil
}

func collector(t *testing.T, repo *memoryRepo, now func() time.Time) *Service {
	t.Helper()
	s, err := New(t.Context(), Options{Repository: repo, Now: now, HistoryDays: func() int { return 30 }, Epoch: "test", Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCollectorRetryPauseResumeAndPolicyBarriers(t *testing.T) {
	at := int64(1800000000000)
	repo := &memoryRepo{config: BatteryConfig{Revision: 1, Enabled: true, RetentionDays: 365, CardContext: true}, fail: true}
	s := collector(t, repo, func() time.Time { return time.UnixMilli(at) })
	s.Update("ready", []actor.Snapshot{report(at)})
	if err := s.Flush(t.Context()); err == nil {
		t.Fatal("failed write succeeded")
	}
	if len(s.dirty) != 1 {
		t.Fatal("failed flush lost buffered data")
	}
	s.SetRecording([]players.Record{{ID: "p", HistoryPaused: true, HistoryRevision: 1}})
	repo.fail = false
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.samples) != 1 || repo.samples[0].CardID != "" || repo.samples[0].Battery == nil {
		t.Fatal(repo.samples)
	}
	at += 60000
	s.SetRecording([]players.Record{{ID: "p", HistoryRevision: 2}})
	v := report(at)
	s.Update("ready", []actor.Snapshot{v})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if repo.samples[len(repo.samples)-1].CardID != "" {
		t.Fatal("resume reused cached context")
	}
	at += 60000
	s.Update("ready", []actor.Snapshot{report(at)})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if repo.samples[len(repo.samples)-1].CardID != "CardA" {
		t.Fatal("new context missing")
	}
}

func TestCollectorConfigFailureConfirmationAndFreshRestart(t *testing.T) {
	at := int64(1800000000000)
	repo := &memoryRepo{config: BatteryConfig{Revision: 1, Enabled: true, RetentionDays: 365}}
	s := collector(t, repo, func() time.Time { return time.UnixMilli(at) })
	change := BatteryConfigChange{Config: s.Config()}
	change.Config.RetentionDays = 30
	if _, err := s.Configure(t.Context(), change); !errors.Is(err, ErrConfirmation) {
		t.Fatal(err)
	}
	change.ConfirmShortening = true
	repo.fail = true
	if _, err := s.Configure(t.Context(), change); err == nil || s.Config().RetentionDays != 365 {
		t.Fatal(err)
	}
	repo.fail = false
	config, err := s.Configure(t.Context(), change)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Configure(t.Context(), change); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	s.Update("ready", []actor.Snapshot{report(at)})
	if len(s.dirty) != 0 {
		t.Fatal("policy change reused old receipts")
	}
	at += 60000
	s.Update("ready", []actor.Snapshot{report(at)})
	if len(s.dirty) != 1 || config.RetentionDays != 30 {
		t.Fatal(config)
	}
}

func TestCollectorConcurrentPublicationRecordingAndFlush(t *testing.T) {
	at := int64(1800000000000)
	s := collector(t, &memoryRepo{config: BatteryConfig{Revision: 1, Enabled: true, RetentionDays: 365}}, func() time.Time { return time.UnixMilli(at) })
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 50 {
			s.Update("ready", []actor.Snapshot{report(at)})
		}
	})
	workers.Go(func() {
		for range 50 {
			if err := s.Flush(t.Context()); err != nil {
				t.Error(err)
			}
		}
	})
	workers.Go(func() {
		for range 50 {
			s.SetRecording([]players.Record{{ID: "p", HistoryPaused: true, HistoryRevision: 1}})
		}
	})
	workers.Wait()
}

func TestCollectorBufferLimitMarksRecoveryGap(t *testing.T) {
	at := int64(1800000000000)
	repo := &memoryRepo{config: BatteryConfig{Revision: 1, Enabled: true, RetentionDays: 365}}
	s := collector(t, repo, func() time.Time { return time.UnixMilli(at) })
	for i := range PendingLimit + 10 {
		v := report(at)
		v.Battery = ptr(int64(i % 2))
		s.Update("ready", []actor.Snapshot{v})
		at += 15000
	}
	if len(s.dirty) != PendingLimit {
		t.Fatal(len(s.dirty))
	}
	before := s.states["p"].saved.SessionID
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Update("ready", []actor.Snapshot{report(at)})
	if len(s.dirty) != 1 || s.states["p"].saved.SessionID == before {
		t.Fatal("overflow recovery hid a gap")
	}
}

func TestCollectorUnknownSnapshotWithNoFreshClocksBreaksContinuity(t *testing.T) {
	at := int64(1800000000000)
	s := collector(t, &memoryRepo{config: BatteryConfig{Revision: 1, Enabled: true, RetentionDays: 365}}, func() time.Time { return time.UnixMilli(at) })
	s.Update("ready", []actor.Snapshot{report(at)})
	before := s.states["p"].saved.SessionID
	at += 10000
	s.Update("ready", []actor.Snapshot{{Player: actor.Identity{ID: "p"}, Connection: "online"}})
	at += 50000
	s.Update("ready", []actor.Snapshot{report(at)})
	if s.states["p"].saved.SessionID == before {
		t.Fatal("unavailable telemetry bridged a gap")
	}
}
