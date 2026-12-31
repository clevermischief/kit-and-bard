package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRecordingPreferencePreservesOmittedFieldsAndRejectsStaleWrites(t *testing.T) {
	f, source, _ := preferenceFixture(t, "none")
	if _, err := source.Preferences(t.Context()); err != nil {
		t.Fatal(err)
	}
	body := `{"revision":1,"players":[{"id":"a","alias":"","hidden":false,"history_paused":true},{"id":"b","alias":"","hidden":false}]}`
	w := f.request(t, "PUT", "/api/v1/players/preferences", body)
	var result PlayerPreferences
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Players[0].HistoryPaused || result.Players[1].HistoryPaused {
		t.Fatal(w.Code, w.Body)
	}
	if !source.ControlAllowed("a") {
		t.Fatal("recording pause disabled live control")
	}
	if w := f.request(t, "PUT", "/api/v1/players/preferences", body); w.Code != 409 {
		t.Fatal("stale write accepted", w.Code)
	}
	for _, value := range []string{`"yes"`, `1`, `{}`} {
		bad := strings.Replace(body, `"history_paused":true`, `"history_paused":`+value, 1)
		if w := f.request(t, "PUT", "/api/v1/players/preferences", bad); w.Code != 400 {
			t.Fatal(value, w.Code)
		}
	}
	body = `{"revision":2,"players":[{"id":"a","alias":"","hidden":false,"history_paused":null},{"id":"b","alias":"","hidden":false}]}`
	w = f.request(t, "PUT", "/api/v1/players/preferences", body)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Players[0].HistoryPaused {
		t.Fatal("omitted/null pause changed saved policy", w.Code, w.Body)
	}
	if f.calls.Load() != 0 {
		t.Fatal("local recording preference contacted provider")
	}
}

// A hidden player keeps its own settings: settings are admitted, live controls are not.
func TestHiddenPlayerKeepsSettingsButNotControls(t *testing.T) {
	f, source, _ := preferenceFixture(t, "none")
	if _, err := source.Preferences(t.Context()); err != nil {
		t.Fatal(err)
	}
	body := `{"revision":1,"players":[{"id":"a","alias":"","hidden":true},{"id":"b","alias":"","hidden":false}]}`
	if w := f.request(t, "PUT", "/api/v1/players/preferences", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if source.ControlAllowed("a") || !source.SettingsAllowed("a") {
		t.Fatal("hidden player: controls admitted or settings refused")
	}
	if !source.ControlAllowed("b") || !source.SettingsAllowed("b") {
		t.Fatal("visible player refused")
	}
	if source.SettingsAllowed("never-discovered") {
		t.Fatal("unknown player admitted to settings")
	}
}
