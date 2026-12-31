package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/library"
	"kitandbard/internal/listeners"
	"kitandbard/internal/modules"
	"kitandbard/internal/shortcuts"
	"kitandbard/internal/yoto"
)

func TestShortcutCutoffAfterGiftHold(t *testing.T) {
	ctx := t.Context()
	commander := commandFunc(func(context.Context, string, actor.ControlRequest) error { t.Error("unexpected play"); return nil })
	f, events := shortcutFixture(t, "none", commander)
	cards := seedShortcutGifts(t, f)
	source, err := library.New(library.Options{Repository: f.store, Quarantine: f.store, Embargo: f.store, Now: time.Now, AccountVersion: f.vault.AuthorizationVersion, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { t.Fatal("unexpected fetch"); return nil, nil }})
	requireFixtureOK(t, err)
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Commands: commander, Inspector: wholeCardInspector{}, Library: source, Shortcuts: f.store.PlayerCards(f.store.LibraryAdmission())}})
	requireFixtureOK(t, err)
	path := "/api/v1/players/invented/shortcuts"

	list := readLimitedShortcuts(t, f, path)
	for i := range list.Pinned {
		if list.Pinned[i].ID != cards[i].ID || list.Recent[i].ID != cards[23-i].ID {
			t.Fatalf("position %d: %+v, %+v", i, list.Pinned[i], list.Recent[i])
		}
	}
	requireFixtureOK(t, f.store.SetQuarantine(ctx, false))
	list = readLimitedShortcuts(t, f, path)
	if list.Pinned[0].ID != "Gift" || list.Recent[0].ID != "Gift" {
		t.Fatal("disabling hold did not restore gift")
	}
	requireFixtureOK(t, f.store.SetQuarantine(ctx, true))
	if _, err := source.Current(ctx); err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "POST", path+"/Gift/play", shortcutBody()); w.Code != 409 {
		t.Fatal("changed gift eligibility", w.Code)
	}
	snapshot, err := source.Current(ctx)
	if err != nil || len(snapshot.Held) != 1 {
		t.Fatal("held gifts", snapshot.Held, err)
	}
	requireFixtureOK(t, f.store.ReleaseGifts(ctx, []library.GiftRef{snapshot.Held[0].Gift}))
	if readLimitedShortcuts(t, f, path).Pinned[0].ID != "Gift" {
		t.Fatal("released gift missing")
	}
}

func readLimitedShortcuts(t *testing.T, f *accountFixture, path string) shortcuts.List {
	t.Helper()
	w := f.request(t, "GET", path, "")
	var list shortcuts.List
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil {
		t.Fatal(w.Code, w.Body)
	}
	if len(list.Pinned) != 24 || len(list.Recent) != 24 {
		t.Fatalf("pinned %d, recent %d", len(list.Pinned), len(list.Recent))
	}
	return list
}

func seedShortcutGifts(t *testing.T, f *accountFixture) []yoto.LibraryCard {
	t.Helper()
	ctx := t.Context()
	cards := []yoto.LibraryCard{{ID: "CardA", Title: "Story 1", Kind: "official"}}
	for i := 2; i <= 24; i++ {
		cards = append(cards, yoto.LibraryCard{ID: fmt.Sprint("Card", i), Title: fmt.Sprint("Story ", i), Kind: "official"})
	}
	requireFixtureOK(t, f.store.SetQuarantine(ctx, false))
	requireFixtureOK(t, f.store.SaveLibrary(ctx, library.Snapshot{Cards: cards, SyncedAt: 2000}))
	requireFixtureOK(t, f.store.SetQuarantine(ctx, true))
	cards = append(cards, yoto.LibraryCard{ID: "Gift", Title: "AAA", Kind: "official"})
	requireFixtureOK(t, f.store.SaveLibrary(ctx, library.Snapshot{Cards: cards, SyncedAt: 3000}))
	for _, c := range cards[1:] {
		_, err := f.store.SaveAnnotation(ctx, library.Annotation{CardID: c.ID, Visibility: "library", Pinned: true})
		requireFixtureOK(t, err)
	}
	entries := make([]history.Entry, len(cards))
	for i, c := range cards {

		at := int64(5000 + i)
		entries[i] = history.Entry{ID: c.ID, CardID: c.ID, PlayerID: "invented", StartedAt: at, EndedAt: at}
	}
	requireFixtureOK(t, f.store.SaveHistory(ctx, entries, 0))
	return cards
}

func TestHeardSessionsCorrectOnlyOnePlaybackAcrossMidnight(t *testing.T) {
	midnight := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	minute := time.Minute.Milliseconds()
	at := midnight.UnixMilli()
	entries := []history.Entry{
		{ID: "e1", PlayerID: "p", CardID: "C", StartedAt: at - minute, EndedAt: at, Source: "physical", SourceStartedAt: at - minute},
		{ID: "chapter", PlayerID: "p", CardID: "C", StartedAt: at + minute, EndedAt: at + 2*minute, Source: "physical", SourceStartedAt: at - minute},
		{ID: "remote", PlayerID: "p", CardID: "C", StartedAt: at + 4*minute, EndedAt: at + 5*minute, Source: "kit_and_bard", SourceStartedAt: at + 4*minute},
	}
	var asked history.Filter
	source := &fakeHeard{}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.History = fakeHistory{entries, &asked}
		o.Heard = source
		o.Now = func() time.Time { return midnight.Add(13 * time.Hour) }
	})
	w := f.request(t, "GET", "/api/v1/history/listeners/sessions?range=today", "")
	var report HeardSessionsView
	requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), &report))
	if w.Code != 200 || len(report.Sessions) != 2 {
		t.Fatal(w.Code, w.Body)
	}
	first := report.Sessions[1]
	if !first.Editable || first.Day != "2026-11-22" || first.Start != at || !slices.Equal(first.Entries, []string{"e1", "chapter"}) || len(report.Entries) != 1 {
		t.Fatal(report)
	}
	w = f.request(t, "GET", "/api/v1/history/sessions?first_day=2026-11-22&last_day=2026-11-22", "")
	var activity history.ActivityDays
	requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), &activity))
	if w.Code != 200 || len(activity.Sessions) != 2 || activity.Sessions[0].Session.ID != "remote" {
		t.Fatal(w.Code, w.Body)
	}
	body, _ := json.Marshal(HeardInput{Entries: first.Entries, Listeners: []int64{}})
	w = f.request(t, "PUT", "/api/v1/history/listeners", string(body))
	if w.Code != 204 || !slices.Equal(source.entries, first.Entries) || len(source.ids) != 0 {
		t.Fatal(w.Code, source.entries)
	}
}

func TestHeardSessionLimitsAndHouseholdDay(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 28, 23, 30, 0, 0, time.UTC).In(loc)
	choice, f, ok := heardDays("auto", now)
	if !ok || choice != "yesterday" || time.UnixMilli(f.From).In(loc).Day() != 28 {
		t.Fatal(choice, f)
	}
	_, f, _ = heardDays("today", now)
	if f.To-f.From != (23 * time.Hour).Milliseconds() {
		t.Fatal("DST day", f)
	}
	scan := history.Filter{From: f.From - 86400000, To: f.To + 86400000}
	entries := make([]history.Entry, listeners.MaxHeardEntries+1)
	for i := range entries {
		entries[i] = history.Entry{ID: fmt.Sprint(i), PlayerID: "p", CardID: "a", StartedAt: f.From + int64(i), EndedAt: f.From + int64(i+1)}
	}
	if rows := heardRows(entries, f, scan, loc); len(rows) != 1 || rows[0].Editable {
		t.Fatal("oversize correction enabled")
	}
	entries[0].StartedAt = scan.From
	if rows := heardRows(entries[:1], f, scan, loc); len(rows) != 1 || rows[0].Editable {
		t.Fatal("partial correction enabled")
	}
}

func requireFixtureOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
