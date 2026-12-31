package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kitandbard/internal/battery"
	"kitandbard/internal/history"
)

func reportReader(store *Store) *PlayerReports {
	return store.PlayerReports(store.LibraryReportMetadata())
}

func isolatedReports(t *testing.T) (*PlayerReports, *PlayerReports) {
	t.Helper()
	snapshot, staging := frozenPreparationFixture(t, "instance_export.sql", "separation_details.sql", "report_metadata.sql")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal(err)
	}
	source := reportDatabase(t, snapshot, declaredSchema("tenant"))
	players := reportDatabase(t, filepath.Join(staging, "players.db"), declaredSchema("players"))
	library := reportDatabase(t, filepath.Join(staging, "library.db"), declaredSchema("library"))
	return &PlayerReports{read: source, metadata: &LibraryReportMetadata{read: source}},
		&PlayerReports{read: players, metadata: &LibraryReportMetadata{read: library}}
}

func reportDatabase(t *testing.T, path string, version int) *sql.DB {
	t.Helper()
	db, err := openImmutableDatabase(t.Context(), path, version)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestReportsReadSeparateOwnerDatabasesWithIdenticalResults(t *testing.T) {
	t.Parallel()
	combined, separate := isolatedReports(t)
	for _, query := range []string{"", "story", "fallback", "unmatched"} {
		filter := history.Filter{From: 1000, To: 5000, Search: query}
		total := compareHistoryPages(t, combined, separate, filter)
		want, err := combined.HistoryReport(t.Context(), filter)
		got, otherErr := separate.HistoryReport(t.Context(), filter)
		if err != nil || otherErr != nil || !reflect.DeepEqual(got, want) || total != len(got) {
			t.Fatal("split report/search differs from page results", err, otherErr)
		}
	}
	assertReportTitlePrecedence(t, separate)
	filter := reportBatteryFilter()
	want, err := combined.BatteryReport(t.Context(), filter)
	got, otherErr := separate.BatteryReport(t.Context(), filter)
	if err != nil || otherErr != nil || !reflect.DeepEqual(got, want) || len(got.Samples) != 258 {
		t.Fatal("split battery report differs", err, otherErr)
	}
	last := got.Samples[len(got.Samples)-1]
	if last.CardID != "CardA" || last.CardTitle != "Story <&>" {
		t.Fatal("battery metadata did not override stale Players title")
	}
}

func compareHistoryPages(t *testing.T, combined, separate *PlayerReports, filter history.Filter) int {
	t.Helper()
	total := 0
	for {
		want, err := combined.History(t.Context(), filter)
		got, otherErr := separate.History(t.Context(), filter)
		if err != nil || otherErr != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("split history page differs", err, otherErr)
		}
		total += len(got.Entries)
		if got.Next == "" {
			return total
		}
		parts := strings.SplitN(got.Next, ":", 2)
		filter.CursorTime, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		filter.CursorID = parts[1]
	}
}

func assertReportTitlePrecedence(t *testing.T, reports *PlayerReports) {
	t.Helper()
	rows, err := reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 5000, Search: "fallback"})
	if err != nil || len(rows) != 1 || rows[0].CardTitle != "Fallback card title" || rows[0].Inspectable {
		t.Fatal("unknown library card lost Players title fallback")
	}
	rows, err = reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 5000, Search: "story"})
	if err != nil || len(rows) != 514 || rows[0].CardTitle != "Story <&>" || !rows[0].Inspectable {
		t.Fatal("library title search/inspectability changed")
	}
}

func reportBatteryFilter() battery.Filter {
	return battery.Filter{PlayerID: "visible", From: 1799998000000, To: 1800000000001, Now: 1800000000000, HistoryCutoff: 1}
}

type reportMetadataFunc func(context.Context, []string) (map[string]string, error)

func (f reportMetadataFunc) ReadReportMetadata(ctx context.Context, ids []string) (map[string]string, error) {
	return f(ctx, ids)
}
