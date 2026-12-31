package storage

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kitandbard/internal/history"
)

func TestReportMetadataSeesOnlyVisibleAndRetainedCardIDs(t *testing.T) {
	t.Parallel()
	_, reports := isolatedReports(t)
	var requests [][]string
	reports.metadata = reportMetadataFunc(func(_ context.Context, ids []string) (map[string]string, error) {
		requests = append(requests, append([]string(nil), ids...))
		return map[string]string{"CardA": "Visible title", "": "forbidden empty-card title", "hidden-private-card": "hidden title"}, nil
	})
	rows, err := reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 5000})
	if err != nil || len(requests) != 1 || !reflect.DeepEqual(requests[0], []string{"CachedOnly", "CardA"}) {
		t.Fatal("metadata request included hidden/inactive cards or duplicate IDs", requests, err)
	}
	for _, row := range rows {
		if row.PlayerID != "visible" || (row.CardID == "" && (row.Inspectable || row.CardTitle != "")) {
			t.Fatal("metadata restored a filtered record or empty-card title")
		}
	}
	assertBatteryMetadataPrivacy(t, reports, &requests)
}

func assertBatteryMetadataPrivacy(t *testing.T, reports *PlayerReports, requests *[][]string) {
	t.Helper()
	*requests = nil
	filter := reportBatteryFilter()
	if _, err := reports.BatteryReport(t.Context(), filter); err != nil || !reflect.DeepEqual(*requests, [][]string{{"CardA"}}) {
		t.Fatal("battery did not request only retained context", *requests, err)
	}
	*requests = nil
	filter.HistoryCutoff = 1800000000000
	report, err := reports.BatteryReport(t.Context(), filter)
	if err != nil || len(*requests) != 0 || len(report.Samples) != 258 {
		t.Fatal("expired context initiated metadata lookup or removed telemetry", err)
	}
	for _, sample := range report.Samples {
		if sample.CardID != "" || sample.CardTitle != "" || sample.Playback != "" || sample.CardAt != 0 {
			t.Fatal("enrichment resurrected expired context")
		}
	}
	filter.PlayerID = "hidden-private"
	filter.HistoryCutoff = 1
	report, err = reports.BatteryReport(t.Context(), filter)
	if err != nil || len(*requests) != 0 || len(report.Samples) != 0 {
		t.Fatal("hidden player initiated metadata lookup or returned samples", err)
	}
}

func TestReportMetadataFailureAndCancellationReturnNoPartialRows(t *testing.T) {
	t.Parallel()
	_, reports := isolatedReports(t)
	unavailable := errors.New("metadata unavailable")
	reports.metadata = reportMetadataFunc(func(context.Context, []string) (map[string]string, error) { return nil, unavailable })
	page, err := reports.History(t.Context(), history.Filter{From: 1000, To: 5000})
	if !errors.Is(err, unavailable) || len(page.Entries) != 0 || page.Next != "" {
		t.Fatal("metadata failure returned a partial History page")
	}
	entries, err := reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 5000})
	if !errors.Is(err, unavailable) || entries != nil {
		t.Fatal("metadata failure returned partial report rows")
	}
	report, err := reports.BatteryReport(t.Context(), reportBatteryFilter())
	if !errors.Is(err, unavailable) || len(report.Samples) != 0 {
		t.Fatal("metadata failure returned partial battery evidence")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reports.metadata = reportMetadataFunc(func(context.Context, []string) (map[string]string, error) {
		cancel()
		return map[string]string{"CardA": "Late title"}, nil
	})
	page, err = reports.History(ctx, history.Filter{From: 1000, To: 5000})
	if !errors.Is(err, context.Canceled) || len(page.Entries) != 0 {
		t.Fatal("late metadata ignored cancellation")
	}
}
