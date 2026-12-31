package storage

import (
	"testing"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/history"
)

func TestRuntimePlayersPreservePrivacyAndAtomicRetention(t *testing.T) {
	t.Parallel()
	_, r := activatedRuntimeFixture(t)
	reports := r.Players.PlayerReports(r.Library.LibraryReportMetadata())
	assertRuntimeHistoryPrivacy(t, reports)
	cards := r.Players.PlayerCards(r.Library.LibraryAdmission())
	view, err := cards.Bookmark(t.Context(), "CardA")
	if err != nil || len(view.Points) != 1 || view.Points[0].PlayerID != "visible" {
		t.Fatal("bookmark privacy changed", err)
	}
	if _, err := cards.SetBookmark(t.Context(), bookmarks.Change{CardID: "CardA", Revision: view.Revision, Enabled: false, Now: 1800000000000}); err != nil {
		t.Fatal(err)
	}
	if _, err := cards.Shortcuts(t.Context(), "visible", nil); err != nil {
		t.Fatal(err)
	}
	filter := battery.Filter{PlayerID: "visible", From: 1, To: 1800000000001, Now: 1800000000000, HistoryCutoff: 1}
	before, err := reports.BatteryReport(t.Context(), filter)
	if err != nil || len(before.Samples) != 1 || before.Samples[0].CardID == "" {
		t.Fatal("retained context lost", err)
	}
	if err := r.Players.ApplyHistoryRetention(t.Context(), 1, 1, time.UnixMilli(1800172800000)); err != nil {
		t.Fatal(err)
	}
	days, err := r.Players.HistoryRetention(t.Context())
	if err != nil || days != 1 {
		t.Fatal("retention policy not committed", err)
	}
	after, err := reports.BatteryReport(t.Context(), filter)
	if err != nil || len(after.Samples) != 1 || after.Samples[0].CardID != "" {
		t.Fatal("expired context reappeared", err)
	}
}

func assertRuntimeHistoryPrivacy(t *testing.T, reports *PlayerReports) {
	t.Helper()
	rows, err := reports.HistoryReport(t.Context(), history.Filter{From: 1000, To: 5000})
	if err != nil || len(rows) != 1 {
		t.Fatal("history projection changed", err)
	}
	for _, row := range rows {
		if row.PlayerID != "visible" {
			t.Fatal("hidden/inactive history exposed")
		}
		if row.CardID == "CardA" && row.CardTitle != "Story <&>" {
			t.Fatal("history metadata not composed")
		}
	}
}
