package storage

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/players"
)

func batteryValue[T any](v T) *T { return &v }
func batteryRow(at int64) battery.BatterySample {
	return battery.BatterySample{PlayerID: "a", SessionID: "session-one", At: at, Battery: batteryValue(int64(0)), Charging: batteryValue(false), BatteryAt: at, ChargingAt: at, PolicyRevision: 1}
}
func batteryFilter(at int64) battery.Filter {
	return battery.Filter{PlayerID: "a", From: 1, To: at + 1, Now: at, HistoryCutoff: 1}
}
func batteryStore(t *testing.T) *Store {
	t.Helper()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	return s
}
func batteryPolicy(t *testing.T, s *Store, edit func(*battery.BatteryConfig)) battery.BatteryConfig {
	t.Helper()
	c, err := s.BatteryConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	edit(&c)
	c, err = s.PutBatteryConfig(t.Context(), battery.PolicySave{Change: battery.BatteryConfigChange{Config: c, ConfirmShortening: true}, Cutoff: 1, ContextCutoff: 1})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBatteryMigrationFromFourteenPreservesHousehold(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:14], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutHistoryRetention(t.Context(), 45); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	config, err := s.BatteryConfig(t.Context())
	if err != nil || !config.Enabled || config.CardContext || config.RetentionDays != 365 {
		t.Fatal(config, err)
	}
	days, err := s.HistoryRetention(t.Context())
	if err != nil || days != 45 {
		t.Fatal(days, err)
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || len(collection.Players) != 1 {
		t.Fatal(collection, err)
	}
}

func TestBatteryIdempotencyNullsAndTransactionRollback(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	at := time.Unix(1800000000, 0).UnixMilli()
	sample := batteryRow(at)
	for range 2 {
		if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{sample}, Cutoff: 1, ContextCutoff: 1}); err != nil {
			t.Fatal(err)
		}
	}
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(at))
	if err != nil || len(report.Samples) != 1 {
		t.Fatal(report, err)
	}
	if report.Samples[0].Battery == nil || *report.Samples[0].Battery != 0 || report.Samples[0].Charging == nil || *report.Samples[0].Charging || report.Samples[0].Volume != nil {
		t.Fatal(report)
	}
	valid := batteryRow(at + 60000)
	invalid := batteryRow(at + 120000)
	invalid.Battery = batteryValue(int64(101))
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{valid, invalid}, Cutoff: 1, ContextCutoff: 1}); err == nil {
		t.Fatal("invalid batch committed")
	}
	report, err = reportReader(s).BatteryReport(t.Context(), batteryFilter(at+180000))
	if err != nil || len(report.Samples) != 1 {
		t.Fatal("partial batch", report, err)
	}
}

func TestBatteryPolicyConflictConfirmationAndHiddenPrivacy(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	at := time.Unix(1800000000, 0).UnixMilli()
	c, err := s.BatteryConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.RetentionDays = 30
	change := battery.PolicySave{Change: battery.BatteryConfigChange{Config: c}, Cutoff: 1, ContextCutoff: 1}
	if _, err := s.PutBatteryConfig(t.Context(), change); !errors.Is(err, battery.ErrConfirmation) {
		t.Fatal(err)
	}
	change.Change.ConfirmShortening = true
	c, err = s.PutBatteryConfig(t.Context(), change)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutBatteryConfig(t.Context(), change); !errors.Is(err, battery.ErrConflict) {
		t.Fatal(err)
	}
	sample := batteryRow(at)
	sample.PolicyRevision = c.Revision
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{sample}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Hidden: true}, {ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(at))
	if err != nil || len(report.Samples) != 0 {
		t.Fatal("hidden report", report, err)
	}
	export, err := s.ExportSnapshot(t.Context(), []string{"players.battery"}, func() time.Time { return time.UnixMilli(at) })
	if err != nil || string(export.Sections["players.battery"]) != "[]" {
		t.Fatal("hidden export", export, err)
	}
}

func TestBatteryPruningPreservesBoundaryAndIndependentContext(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	now := time.Unix(1800000000, 0)
	cutoff := now.Add(-30 * 24 * time.Hour).UnixMilli()
	rows := []battery.BatterySample{batteryRow(cutoff - 1), batteryRow(cutoff), batteryRow(now.UnixMilli())}
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: rows, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	c, err := s.BatteryConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.RetentionDays = 30
	if _, err := s.PutBatteryConfig(t.Context(), battery.PolicySave{Change: battery.BatteryConfigChange{Config: c, ConfirmShortening: true}, Cutoff: cutoff, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(now.UnixMilli()))
	if err != nil || len(report.Samples) != 2 || report.Samples[0].At != cutoff {
		t.Fatal(report, err)
	}
	raw, err := json.Marshal(report)
	if err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
}

func TestBatteryOversizedReportFailsWithoutPartialEvidence(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "battery_report_limit.sql")); err != nil {
		t.Fatal(err)
	}
	f := battery.Filter{PlayerID: "a", From: 1800000000000, To: 1800000050001, Now: 1800000050000, HistoryCutoff: 1}
	if _, err := reportReader(s).BatteryReport(t.Context(), f); !errors.Is(err, battery.ErrTooLarge) {
		t.Fatal(err)
	}
	f.From = 1800000049950
	report, err := reportReader(s).BatteryReport(t.Context(), f)
	if err != nil || len(report.Samples) != 51 {
		t.Fatal(report.Summary, err)
	}
}
