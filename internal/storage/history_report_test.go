package storage

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestHistoryReportRejectsOversizeWithoutTruncation(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "history_report_limit.sql")); err != nil {
		t.Fatal(err)
	}
	metadataCalls := 0
	reports := s.PlayerReports(reportMetadataFunc(func(context.Context, []string) (map[string]string, error) {
		metadataCalls++
		return nil, errors.New("oversized report must not read metadata")
	}))
	rows, err := reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 3000})
	if !errors.Is(err, history.ErrReportTooLarge) || rows != nil {
		t.Fatal(len(rows), err)
	}
	page, err := reports.History(t.Context(), history.Filter{From: 1000, To: 3000, Search: "unrelated"})
	if !errors.Is(err, history.ErrReportTooLarge) || len(page.Entries) != 0 {
		t.Fatal(page, err)
	}
	if metadataCalls != 0 {
		t.Fatal("oversized History candidate range performed metadata work")
	}
}

func TestHistoryReportIncludesAllPagesAndFiltersPrivatePlayers(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	var entries []history.Entry
	for i := range 105 {
		entries = append(entries, history.Entry{ID: fmt.Sprint(i), PlayerID: "a", CardID: "CardA", StartedAt: 1000, EndedAt: 4000})
	}
	entries = append(entries, history.Entry{ID: "private", PlayerID: "b", StartedAt: 1000, EndedAt: 4000})
	if err := s.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Alias: "Reading shelf"}, {ID: "b", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	f := history.Filter{From: 2000, To: 3000, CursorTime: 1, CursorID: "ignored"}
	rows, err := reportReader(s).HistoryReport(t.Context(), f)
	if err != nil || len(rows) != 105 {
		t.Fatal(len(rows), err)
	}
	for _, row := range rows {
		if row.PlayerID != "a" || row.PlayerName != "Reading shelf" {
			t.Fatal(row)
		}
	}
	f.Player = "b"
	rows, err = reportReader(s).HistoryReport(t.Context(), f)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
