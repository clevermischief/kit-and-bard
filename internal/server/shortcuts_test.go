package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/shortcuts"
	"kitandbard/internal/yoto"
)

type shortcutLibrary struct{}

func (shortcutLibrary) Current(context.Context) (library.Snapshot, error) {
	return library.Snapshot{Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Story", Kind: "official"}}}, nil
}
func (l shortcutLibrary) Sync(ctx context.Context) (library.Snapshot, error) { return l.Current(ctx) }

type wholeCardInspector struct{}

func (wholeCardInspector) Detail(context.Context, string) (yoto.CardDetail, error) {
	return yoto.CardDetail{}, nil
}
func (wholeCardInspector) AllowStart(s yoto.CardSelection) bool {
	return s.CardID == "CardA" && s.Revision == strings.Repeat("b", 64) && s.ChapterKey == "" && s.TrackKey == ""
}
func (f wholeCardInspector) ValidateSelection(_ context.Context, s yoto.CardSelection) error {
	if !f.AllowStart(s) {
		return library.ErrSelectionChanged
	}
	return nil
}

func shortcutFixture(t *testing.T, mode string, commander PlayerCommander) (*accountFixture, *PlayerEvents) {
	t.Helper()
	f, events := commandFixture(t, mode, commander)
	if err := f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "invented", Name: "Shelf", Model: "mini", Active: true}}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Story", Kind: "official"}}, SyncedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.SaveAnnotation(t.Context(), library.Annotation{CardID: "CardA", Pinned: true, Visibility: "library"}); err != nil {
		t.Fatal(err)
	}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players,
		AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader,
		Players: events, Commands: commander, Inspector: wholeCardInspector{}, Library: shortcutLibrary{}, Shortcuts: f.store.PlayerCards(f.store.LibraryAdmission()),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return f, events
}

func shortcutBody() string {
	return `{"player_id":"invented","control_revision":"` + strings.Repeat("a", 64) + `","detail_revision":"` + strings.Repeat("b", 64) + `","chapter_key":"","track_key":""}`
}

func TestShortcutReadAndWholeCardDispatchRecheckLocalChoices(t *testing.T) {
	var calls atomic.Int32
	f, _ := shortcutFixture(t, "none", commandFunc(func(_ context.Context, id string, req actor.ControlRequest) error {
		calls.Add(1)
		assertWholeShortcutRequest(t, id, req)
		return nil
	}))
	w := f.request(t, "GET", "/api/v1/players/invented/shortcuts", "")
	var list shortcuts.List
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Pinned) != 1 || list.Pinned[0].ID != "CardA" || len(list.Recent) != 0 {
		t.Fatal(w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private shortcuts cacheable")
	}
	path := "/api/v1/players/invented/shortcuts/CardA/play"
	if w := f.request(t, "POST", path, shortcutBody()); w.Code != 202 || calls.Load() != 1 {
		t.Fatal(w.Code, w.Body)
	}
	if _, err := f.store.SaveAnnotation(t.Context(), library.Annotation{CardID: "CardA", Revision: 1, Pinned: true, Visibility: "archived"}); err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "POST", path, shortcutBody()); w.Code != 409 || calls.Load() != 1 {
		t.Fatal("stale archived card launched", w.Code, w.Body)
	}
}

func assertWholeShortcutRequest(t *testing.T, id string, req actor.ControlRequest) {
	t.Helper()
	if id != "invented" || req.Action != "card_start" || req.Start.CardID != "CardA" || req.Start.ChapterKey != "" || req.Start.TrackKey != "" {
		t.Error("wrong shortcut target")
	}
}

func TestShortcutRetainsActorStateGuardsAndMembershipFiltering(t *testing.T) {
	f, _ := shortcutFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return actor.ErrControlChanged }))
	w := f.request(t, "POST", "/api/v1/players/invented/shortcuts/CardA/play", shortcutBody())
	if w.Code != 409 {
		t.Fatal("actor rejection lost", w.Code, w.Body)
	}
	got := presentShortcuts([]shortcuts.Card{{ID: "CardA", ObservedAt: 1234}, {ID: "Removed", Title: "Must not appear"}}, []yoto.LibraryCard{{ID: "CardA", Title: "Current title"}})
	if len(got) != 1 || got[0].Title != "Current title" || got[0].ObservedAt != 1234 {
		t.Fatal(got)
	}
	if f.calls.Load() != 0 {
		t.Fatal("shortcut used upstream transport")
	}
}

func TestShortcutRoutesRejectForeignTargetsAndRequireAdmin(t *testing.T) {
	f, events := shortcutFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error {
		t.Error("rejected shortcut dispatched")
		return nil
	}))
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"/api/v1/players/invented/shortcuts/CardA/play", strings.Replace(shortcutBody(), `"invented"`, `"other"`, 1), 400},
		{"/api/v1/players/invented/shortcuts/CardA/play", strings.Replace(shortcutBody(), `"chapter_key":""`, `"chapter_key":"chapter"`, 1), 400},
		{"/api/v1/players/invented/shortcuts/Other/play", shortcutBody(), 409},
	} {
		if w := f.request(t, "POST", tc.path, tc.body); w.Code != tc.code {
			t.Fatal(w.Code, w.Body)
		}
	}
	events.Replace(PlayerList{Status: "ready", Players: []PlayerView{}})
	if w := f.request(t, "GET", "/api/v1/players/invented/shortcuts", ""); w.Code != 404 {
		t.Fatal("hidden player exposed", w.Code)
	}
	if w := f.request(t, "POST", "/api/v1/players/invented/shortcuts/CardA/play", shortcutBody()); w.Code != 404 {
		t.Fatal(w.Code)
	}
	admin, _ := shortcutFixture(t, "admin", nil)
	if w := admin.request(t, "GET", "/api/v1/players/invented/shortcuts", ""); w.Code != 401 {
		t.Fatal("admin boundary missing", w.Code)
	}
}

func TestShortcutMutationKeepsRequestProtections(t *testing.T) {
	f, _ := shortcutFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error {
		t.Error("unprotected shortcut dispatched")
		return nil
	}))
	for _, tc := range []struct{ content, origin, host string }{
		{"text/plain", "http://example.com", "example.com"},
		{"application/json", "http://foreign.test", "example.com"},
		{"application/json", "http://example.com", "foreign.test"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://"+tc.host+"/api/v1/players/invented/shortcuts/CardA/play", strings.NewReader(shortcutBody()))
		r.Header.Set("Content-Type", tc.content)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatal("request guard bypassed", w.Code)
		}
	}
}
