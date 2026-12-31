package server

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/yoto"
)

func preferenceFixture(t *testing.T, mode string) (*accountFixture, *players.Service, *PlayerEvents) {
	t.Helper()
	events := testEvents(t)
	f := testAccounts(t, mode, "http://example.com")
	source, err := players.New(t.Context(), players.Options{Repository: f.store, Logger: slog.New(slog.DiscardHandler),
		Publish: func(status string, snapshots []actor.Snapshot, replace bool) {
			fleet := PlayerList{Status: status, Players: []PlayerView{}}
			for _, snapshot := range snapshots {
				fleet.Players = append(fleet.Players, ProjectPlayer(snapshot, map[string]string{"private-card": "Private title"}))
			}
			if replace {
				events.Replace(fleet)
			} else {
				events.Publish(fleet)
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(),
		Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players,
			AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now,
			Random: strings.NewReader("unused"), Players: events, PlayerSettings: source,
		}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	battery := int64(42)
	source.Update("ready", []actor.Snapshot{
		{Player: actor.Identity{ID: "a", Name: "Original A"}, Connection: "online", Playback: "playing", CardPresence: "physical", LastCardID: "private-card", CardID: "private-card", Battery: &battery},
		{Player: actor.Identity{ID: "b", Name: "Original B"}, Connection: "unknown", Playback: "unknown", CardPresence: "unknown"},
	})
	return f, source, events
}

func TestPreferencesSaveFiltersRESTAndOldSSEHistory(t *testing.T) {
	f, _, events := preferenceFixture(t, "none")
	assertMetadataOnlyPreferences(t, f)
	old := events.latest.id
	client, err := events.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"revision":1,"players":[{"id":"b","alias":"Travel bag","hidden":false},{"id":"a","alias":"Reading nook","hidden":true}]}`
	if w := f.request(t, "PUT", "/api/v1/players/preferences", body); w.Code != 200 {
		t.Fatalf("save failed: %d %s", w.Code, w.Body)
	}
	w := f.request(t, "GET", "/api/v1/players", "")
	var fleet PlayerList
	if err := json.Unmarshal(w.Body.Bytes(), &fleet); err != nil || len(fleet.Players) != 1 || fleet.Players[0].ID != "b" || fleet.Players[0].Name != "Travel bag" {
		t.Fatal("hidden player leaked into REST, or alias/order was not applied")
	}
	if len(events.history) != 1 || len(client.queue) != 1 || strings.Contains((<-client.queue).data, "Private title") {
		t.Fatal("pending SSE retained the hidden player")
	}
	assertPrivateSnapshotNotResumed(t, events, old)
	if w := f.request(t, "PUT", "/api/v1/players/preferences", body); w.Code != 409 {
		t.Fatal("stale settings silently overwrote saved preferences")
	}
	w = f.request(t, "GET", "/api/v1/players/preferences", "")
	if !strings.Contains(w.Body.String(), "Reading nook") || !strings.Contains(w.Body.String(), `"hidden":true`) {
		t.Fatal("hidden player is unavailable for unhide")
	}
	if f.calls.Load() != 0 {
		t.Fatal("local preferences contacted the account")
	}
}

func assertMetadataOnlyPreferences(t *testing.T, f *accountFixture) {
	t.Helper()
	w := f.request(t, "GET", "/api/v1/players/preferences", "")
	var preferences PlayerPreferences
	if err := json.Unmarshal(w.Body.Bytes(), &preferences); err != nil || w.Code != 200 || preferences.Revision != 1 {
		t.Fatal("could not read preferences")
	}
	if strings.Contains(w.Body.String(), "battery") || strings.Contains(w.Body.String(), "private-card") || strings.Contains(w.Body.String(), "Private title") {
		t.Fatal("settings disclosed hidden-player readings or history")
	}
}

func assertPrivateSnapshotNotResumed(t *testing.T, events *PlayerEvents, old string) {
	t.Helper()
	resumed, err := events.subscribe(old)
	if err != nil {
		t.Fatal(err)
	}
	if event := <-resumed.queue; event.id == old || strings.Contains(event.data, "Private title") {
		t.Fatal("Last-Event-ID replay disclosed hidden player")
	}
}

func TestPreferenceWritesValidateAndKeepRequestGuards(t *testing.T) {
	f, source, _ := preferenceFixture(t, "none")
	if _, err := source.Preferences(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{}`, `{"revision":1,"players":null}`, `{"revision":-1,"players":[]}`,
		`{"revision":1,"players":[{"id":"outside","alias":"","hidden":false}]}`,
		`{"revision":1,"players":[{"id":"a","alias":"","hidden":false},{"id":"a","alias":"","hidden":false}]}`,
		`{"revision":1,"players":[],"raw_payload":"private"}`,
	} {
		if w := f.request(t, "PUT", "/api/v1/players/preferences", body); w.Code != 400 {
			t.Fatalf("malformed preferences accepted: %d", w.Code)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), "PUT", "http://example.com/api/v1/players/preferences", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://attacker.invalid")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, request)
	if w.Code != 403 {
		t.Fatal("no-login preference write bypassed Origin guard")
	}
	request = httptest.NewRequestWithContext(t.Context(), "PUT", "http://example.com/api/v1/players/preferences", strings.NewReader(`{}`))
	request.Header.Set("Origin", "http://example.com")
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	w = httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, request)
	if w.Code != 415 {
		t.Fatal("preference write accepted a non-JSON request")
	}
	f, _, _ = preferenceFixture(t, "admin")
	for _, method := range []string{"GET", "PUT"} {
		if w := f.request(t, method, "/api/v1/players/preferences", `{}`); w.Code != 401 {
			t.Fatal("preferences bypassed administrator login")
		}
	}
}
