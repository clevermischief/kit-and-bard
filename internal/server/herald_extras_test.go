package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
)

// A home service's key reaches the player extras and Pause all with their permissions, and
// its commands count as a parent's; a jukebox's do not.
func TestHeraldExtrasAndParentNotice(t *testing.T) {
	var mu sync.Mutex
	sent := []actor.ControlRequest{}
	var parents []string
	f, store, _ := keyFixtureWith(t, "none", commandFunc(func(_ context.Context, _ string, r actor.ControlRequest) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, r)
		return nil
	}), func(o *AccountOptions) {
		o.ParentCommand = func(_ context.Context, id, action string) { parents = append(parents, id+" "+action) }
	})
	store.mu.Lock()
	store.j.Preset = apikey.PresetAutomation
	store.j.Permissions = append(apikey.PresetPermissions(apikey.PresetAutomation), apikey.PermSleepTimer)
	store.mu.Unlock()
	path := "/api/herald/v1/players/invented/commands"
	for _, call := range []struct {
		body string
		code int
	}{
		{`{"action":"sleep_timer","seconds":900}`, 202},
		{`{"action":"sleep_timer"}`, 400},
		{`{"action":"pause","seconds":5}`, 400},
		{`{"action":"night_light","color":{"r":255,"g":120,"b":0}}`, 403}, // not granted
		{`{"action":"pause"}`, 202},
	} {
		if w := heraldRequest(t, f, heraldCall{"POST", path, call.body, keySecret, ""}); w.Code != call.code {
			t.Fatal(call.body, w.Code, w.Body)
		}
	}
	if len(sent) != 2 || sent[0].Action != "sleep_timer" || sent[0].Seconds == nil || *sent[0].Seconds != 900 {
		t.Fatal("sent", sent)
	}
	if len(parents) != 2 || parents[1] != "invented pause" {
		t.Fatal("a home service's command must count as a parent's", parents)
	}
	assertHeraldExtrasScope(t, f)
}

func assertHeraldExtrasScope(t *testing.T, f *accountFixture) {
	t.Helper()
	w := heraldRequest(t, f, heraldCall{"POST", "/api/herald/v1/players/pause-all", `{}`, keySecret, ""})
	var paused PlayerPauseResponse
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &paused) != nil || len(paused.Players) != 1 || paused.Players[0].ID != "invented" {
		t.Fatal("pause all", w.Code, w.Body)
	}
	for _, path := range []string{"/players/invented/battery", "/routines/today?player=invented"} {
		if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1" + path, "", keySecret, ""}); w.Code == http.StatusForbidden || w.Code == http.StatusNotFound && strings.Contains(w.Body.String(), "player_not_allowed") {
			t.Fatal(path, "refused a player in the key", w.Code, w.Body)
		}
	}
	for _, path := range []string{"/players/other/battery", "/routines/today?player=other", "/routines/today"} {
		if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1" + path, "", keySecret, ""}); w.Code != http.StatusNotFound {
			t.Fatal(path, "answered for a player outside the key", w.Code, w.Body)
		}
	}
	if w := heraldRequest(t, f, heraldCall{"POST", "/api/herald/v1/routines/1/run", `{"player_id":"other"}`, keySecret, ""}); w.Code != http.StatusForbidden {
		t.Fatal("a routine ran without routines.run", w.Code, w.Body)
	}
}
