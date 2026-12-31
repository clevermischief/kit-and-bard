package server

import (
	"encoding/json"
	"testing"
)

func TestShellColourAPIIsLocalValidatedAndPreservesOmittedColour(t *testing.T) {
	f, _, events := preferenceFixture(t, "none")
	invalid := `{"revision":1,"players":[{"id":"a","shell_colour":"url(evil)"},{"id":"b"}]}`
	if w := f.request(t, "PUT", "/api/v1/players/preferences", invalid); w.Code != 400 {
		t.Fatal("invalid colour accepted")
	}
	body := `{"revision":1,"players":[{"id":"a","shell_colour":"orange"},{"id":"b","shell_colour":"blue"}]}`
	w := f.request(t, "PUT", "/api/v1/players/preferences", body)
	var preferences PlayerPreferences
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preferences) != nil || preferences.Players[0].ShellColour != "orange" {
		t.Fatal("colour save failed")
	}
	var fleet PlayerList
	if json.Unmarshal([]byte(events.latest.data), &fleet) != nil || fleet.Players[0].ShellColour != "orange" {
		t.Fatal("SSE did not include committed colour")
	}
	w = f.request(t, "PUT", "/api/v1/players/preferences", `{"revision":2,"players":[{"id":"a","alias":"Local"},{"id":"b"}]}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preferences) != nil || preferences.Players[0].ShellColour != "orange" {
		t.Fatal("omitted colour overwrote stored preference")
	}
	if f.calls.Load() != 0 {
		t.Fatal("colour preference contacted upstream")
	}
}
