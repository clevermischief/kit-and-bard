package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
)

// artLibrary answers the played-art lookup with a cover and an icon per chapter.
type artLibrary struct{ *testLibrary }

func (artLibrary) PlayedArt(_ context.Context, items []library.PlayedItem) []library.PlayedArt {
	art := make([]library.PlayedArt, len(items))
	for i, item := range items {
		if item.Card != "" {
			art[i] = library.PlayedArt{CoverURL: "/cover/" + item.Card, IconURL: "/icon/" + item.Chapter, Label: item.Chapter}
		}
	}
	return art
}

// The Simple Activity view, its details and the week chart show covers and chapter icons,
// as the Advanced list does.
func TestHistorySessionsCarryCoversAndIcons(t *testing.T) {
	midnight := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	at := midnight.Add(8 * time.Hour).UnixMilli()
	minute := time.Minute.Milliseconds()
	entries := []history.Entry{
		{ID: "a1", PlayerID: "p", CardID: "CardA", ChapterKey: "1", StartedAt: at, EndedAt: at + minute, Inspectable: true},
		{ID: "a2", PlayerID: "p", CardID: "CardA", ChapterKey: "2", StartedAt: at + minute, EndedAt: at + 2*minute, Inspectable: true},
		{ID: "b1", PlayerID: "q", CardID: "CardB", ChapterKey: "7", StartedAt: at + 3*minute, EndedAt: at + 4*minute, Inspectable: true},
	}
	var asked history.Filter
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.History = fakeHistory{entries, &asked}
		o.Library = artLibrary{&testLibrary{}}
		o.Now = func() time.Time { return midnight.Add(13 * time.Hour) }
	})
	w := f.request(t, "GET", "/api/v1/history/sessions?first_day=2026-11-22&last_day=2026-11-22", "")
	var activity history.ActivityDays
	requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), &activity))
	if w.Code != 200 || len(activity.Sessions) != 2 {
		t.Fatal(w.Code, w.Body)
	}
	seen := 0
	for _, row := range activity.Sessions {
		for _, e := range row.Session.Entries {
			if e.CoverURL != "/cover/"+e.CardID || e.IconURL != "/icon/"+e.ChapterKey || e.ChapterLabel != e.ChapterKey {
				t.Fatalf("entry without its art: %#v", e)
			}
			seen++
		}
	}
	if seen != 3 {
		t.Fatal("entries", seen)
	}
}

func TestSimpleActivitySmoothsReinsertionAcrossReadPaths(t *testing.T) {
	day := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	at := day.Add(8 * time.Hour).UnixMilli()
	entries := []history.Entry{
		{ID: "first", PlayerID: "p", CardID: "CardA", ChapterKey: "current", TrackKey: "one", Source: "physical", SourceStartedAt: at, StartedAt: at, EndedAt: at + 20_000},
		{ID: "reinserted", PlayerID: "p", CardID: "CardA", Source: "physical", SourceStartedAt: at + 95_000,
			InsertionObservedAt: at + 95_000, StartedAt: at + 95_000, EndedAt: at + 125_000},
	}
	f := testAccounts(t, "none", "http://example.com")
	requireFixtureOK(t, f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "p", Name: "Test player", Active: true}}))
	requireFixtureOK(t, f.store.SaveHistory(t.Context(), entries, 0))
	var err error
	f.srv, err = New(Options{
		Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Random: rand.Reader, Heard: &fakeHeard{},
			Now: func() time.Time { return day.Add(13 * time.Hour) }, History: f.store.PlayerReports(f.store.LibraryReportMetadata()), Library: streamLibrary{}},
	})
	requireFixtureOK(t, err)
	read := func(path string, out any) {
		t.Helper()
		w := f.request(t, "GET", path, "")
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body)
		}
		requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), out))
	}
	query := "?first_day=2026-11-22&last_day=2026-11-22"
	var activity history.ActivityDays
	read("/api/v1/history/sessions"+query, &activity)
	if len(activity.Sessions) != 1 {
		t.Fatal(activity)
	}
	got := activity.Sessions[0].Session
	if len(got.Entries) != 2 || got.StartedAt != at || got.EndedAt != at+125_000 {
		t.Fatal(got)
	}
	var advanced history.Page
	read("/api/v1/history"+query, &advanced)
	if len(advanced.Entries) != 2 || advanced.Entries[0].Stream || !advanced.Entries[1].Stream {
		t.Fatal(advanced)
	}
	var summary history.Summary
	read("/api/v1/history/summary"+query, &summary)
	if summary.Milliseconds != 50_000 || len(summary.Sources) != 1 || summary.Sources[0].Sessions != 2 {
		t.Fatal(summary)
	}
	var heard HeardSessionsView
	read("/api/v1/history/listeners/sessions?range=today", &heard)
	if len(heard.Sessions) != 2 || len(heard.Sessions[0].Entries) != 1 || len(heard.Sessions[1].Entries) != 1 {
		t.Fatal(heard)
	}
}

// A playing stream is recorded as rows one keep-alive apart; Simple Activity keeps it one row
// once the library names the track a stream.
func TestSimpleActivityMarksLibraryStreams(t *testing.T) {
	entries := []history.Entry{
		{ID: "stream", CardID: "CardB", ChapterKey: "01", TrackKey: "01"},
		{ID: "audio", CardID: "CardB", ChapterKey: "02", TrackKey: "01"},
	}
	a := &accountHandlers{opts: AccountOptions{Library: streamLibrary{}}}
	a.markStreams(t.Context(), entries)
	if !entries[0].Stream || entries[1].Stream {
		t.Fatal(entries)
	}
}
