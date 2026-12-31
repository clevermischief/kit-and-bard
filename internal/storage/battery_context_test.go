package storage

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/battery"
	"kitandbard/internal/history"
	"kitandbard/internal/players"
	"kitandbard/internal/yoto"
)

func TestBatteryContextPauseGenerationAndDisableCannotReplay(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	at := time.Unix(1800000000, 0).UnixMilli()
	c := batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = true })
	old := batteryRow(at)
	old.PolicyRevision = c.Revision
	old.CardID = "CardA"
	old.Playback = "playing"
	old.CardAt = at
	old.PlaybackAt = at
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", HistoryPaused: batteryValue(true)}, {ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 2, Players: []players.Preference{{ID: "a", HistoryPaused: batteryValue(false)}, {ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{old}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(at))
	if err != nil || len(report.Samples) != 1 || report.Samples[0].CardID != "" {
		t.Fatal("old recording generation leaked", report, err)
	}
	current := old
	current.At += 60000
	current.BatteryAt = current.At
	current.ChargingAt = current.At
	current.CardAt = current.At
	current.PlaybackAt = current.At
	current.RecordingRevision = 2
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{current}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	report, err = reportReader(s).BatteryReport(t.Context(), batteryFilter(current.At))
	if err != nil || report.Samples[1].CardID != "CardA" {
		t.Fatal(report, err)
	}
	batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = false })
	batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = true })
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{current}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	report, err = reportReader(s).BatteryReport(t.Context(), batteryFilter(current.At))
	if err != nil || report.Samples[1].CardID != "" {
		t.Fatal("disabled context returned", report, err)
	}
}

func TestHistoryShortenThenIncreaseCannotResurrectBatteryContext(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	now := time.Unix(1800000000, 0)
	at := now.Add(-60 * 24 * time.Hour).UnixMilli()
	c := batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = true })
	sample := batteryRow(at)
	sample.PolicyRevision = c.Revision
	sample.CardID = "CardA"
	sample.Playback = "playing"
	sample.CardAt = at
	sample.PlaybackAt = at
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{sample}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	h, err := history.New(t.Context(), s, "test", slog.New(slog.DiscardHandler), history.Options{Now: func() time.Time { return now }, RetentionStore: s})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := h.ConfigureRetention(t.Context(), history.RetentionChange{Days: 30, Expected: h.Retention(), ConfirmShortening: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.ConfigureRetention(t.Context(), history.RetentionChange{Days: 365, Expected: policy}); err != nil {
		t.Fatal(err)
	}
	f := batteryFilter(now.UnixMilli())
	report, err := reportReader(s).BatteryReport(t.Context(), f)
	if err != nil || len(report.Samples) != 1 || report.Samples[0].CardID != "" || report.Samples[0].Battery == nil {
		t.Fatal("dependent context resurrected", report, err)
	}
}

func TestBatteryContextUsesCurrentHistoryCutoffBeforeJanitor(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	at := time.Unix(1800000000, 0).UnixMilli()
	c := batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = true })
	sample := batteryRow(at)
	sample.PolicyRevision = c.Revision
	sample.CardID = "CardA"
	sample.Playback = "playing"
	sample.CardAt = at
	sample.PlaybackAt = at
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{sample}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	f := batteryFilter(at)
	f.HistoryCutoff = at + 1
	report, err := reportReader(s).BatteryReport(t.Context(), f)
	if err != nil || len(report.Samples) != 1 || report.Samples[0].CardID != "" || report.Samples[0].Battery == nil {
		t.Fatal(report, err)
	}
	f.HistoryCutoff = 1
	report, err = reportReader(s).BatteryReport(t.Context(), f)
	if err != nil || report.Samples[0].CardID != "CardA" {
		t.Fatal(report, err)
	}
	if err := s.SaveBattery(t.Context(), battery.Batch{Cutoff: 1, ContextCutoff: at + 1, Prune: true}); err != nil {
		t.Fatal(err)
	}
	report, err = reportReader(s).BatteryReport(t.Context(), f)
	if err != nil || report.Samples[0].CardID != "" {
		t.Fatal("pruned context resurrected", report, err)
	}
}

func TestBatteryCollectsRealActorReportsWithoutBrowserAndSurvivesReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1800000000, 0)
	collector, err := battery.New(t.Context(), battery.Options{Repository: s, Now: func() time.Time { return at }, Epoch: "one", HistoryDays: func() int { return 30 }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	packet, err := actor.Decode(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":50,"charging":0,"userVolume":25}}`))
	if err != nil {
		t.Fatal(err)
	}
	state := actor.Apply(actor.New(actor.Identity{ID: "a"}), packet, at)
	collector.Update("ready", []actor.Snapshot{actor.Project(state, at)})
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	s = openTestStore(t, root)
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(at.UnixMilli()))
	if err != nil || len(report.Samples) != 1 || *report.Samples[0].Battery != 50 {
		t.Fatal(report, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reportReader(s).BatteryReport(ctx, batteryFilter(at.UnixMilli())); err == nil {
		t.Fatal("canceled read succeeded")
	}
}
