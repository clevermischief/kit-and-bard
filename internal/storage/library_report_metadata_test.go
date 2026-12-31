package storage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/history"
)

func TestLibraryReportMetadataBatchesPreserveRetainedMembership(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "report_metadata_batches.sql")); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 515)
	for i := 1; i <= 513; i++ {
		ids = append(ids, fmt.Sprintf("Batch%04d", i))
	}
	ids = append(ids, "Batch0001", `'; DROP TABLE library_cards; --`)
	titles, err := s.LibraryReportMetadata().ReadReportMetadata(t.Context(), ids)
	if err != nil || len(titles) != 513 || titles["Batch0513"] != "Title 0513" {
		t.Fatal("batched titles lost a retained card or included unknown input", len(titles), err)
	}
	for _, id := range ids[:513] {
		if titles[id] == "" {
			t.Fatal("missing batched title", id)
		}
	}
}

func TestLibraryReportMetadataRejectsOversizeAndSkipsEmptyStoreAccess(t *testing.T) {
	t.Parallel()
	reader := &LibraryReportMetadata{} // Any attempted store access would panic.
	titles, err := reader.ReadReportMetadata(t.Context(), nil)
	if err != nil || len(titles) != 0 {
		t.Fatal("empty selection accessed library persistence")
	}
	if _, err := reader.ReadReportMetadata(t.Context(), make([]string, history.ReportLimit+1)); err == nil {
		t.Fatal("unbounded metadata selection was accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.ReadReportMetadata(ctx, nil); err != context.Canceled {
		t.Fatal("cancelled metadata selection was accepted")
	}
}

func TestBatteryMetadataBeginsAfterPlayersSnapshotCloses(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	config := batteryPolicy(t, s, func(c *battery.BatteryConfig) { c.CardContext = true })
	sample := batteryRow(1800000000000)
	sample.PolicyRevision = config.Revision
	sample.CardID, sample.Playback, sample.CardAt, sample.PlaybackAt = "CardA", "playing", sample.At, sample.At
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{sample}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	// The library phase needs this same sole reader connection. Keeping the
	// Players transaction open would deadlock until the request deadline.
	s.tenant.read.SetMaxOpenConns(1)
	calls := 0
	reports := s.PlayerReports(reportMetadataFunc(func(ctx context.Context, ids []string) (map[string]string, error) {
		calls++
		config.CardContext = false
		_, err := s.PutBatteryConfig(ctx, battery.PolicySave{Change: battery.BatteryConfigChange{Config: config}, Cutoff: 1, ContextCutoff: 1})
		if err != nil {
			return nil, err
		}
		return s.LibraryReportMetadata().ReadReportMetadata(ctx, ids)
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	report, err := reports.BatteryReport(ctx, batteryFilter(sample.At))
	if err != nil || !report.Config.CardContext || len(report.Samples) != 1 || report.Samples[0].CardTitle != "Invented story" {
		t.Fatal("in-flight report lost its original Players snapshot", err)
	}
	report, err = reports.BatteryReport(ctx, batteryFilter(sample.At))
	if err != nil || report.Config.CardContext || report.Samples[0].CardID != "" || calls != 1 {
		t.Fatal("next snapshot ignored disabled context or ran another metadata read", err)
	}
}
