package notify

import (
	"encoding/json"
	"net/http"
	"testing"
)

func online(battery int64, charging bool) PlayerBattery {
	return PlayerBattery{ID: "a", Name: "Mini", Online: true, Battery: level(battery), Charging: flag(charging)}
}

func TestLevelsAlertOnceAndRearm(t *testing.T) {
	levels, sent := []int{25, 10, 5}, levelsSent{}
	steps := []struct {
		player PlayerBattery
		want   int // level alerted, 0 for none
	}{
		{online(30, false), 0},
		{online(25, false), 25},
		{online(24, false), 0}, // already alerted
		{online(4, false), 5},  // past two levels at once: one alert, for the lowest
		{online(9, false), 0},  // 10 and 5 are still sent
		{online(31, false), 0}, // rearms every level, but crosses none
		{online(25, false), 25},
		{online(24, true), 0},  // charging alone rearms nothing
		{online(24, false), 0}, // unplugged again at the same level: no repeat
		{online(30, true), 0},  // charged five points above 25
		{online(25, false), 25},
	}
	for i, step := range steps {
		due, dueLevels, next := crossings([]PlayerBattery{step.player}, levels, sent)
		got := 0
		if len(due) == 1 {
			got = dueLevels[0]
		}
		if got != step.want || len(due) > 1 {
			t.Fatalf("step %d at %d%%: alerted %d, want %d", i, *step.player.Battery, got, step.want)
		}
		sent = next
	}
}

func TestLevelsIgnoreOfflineAndUnknownPlayers(t *testing.T) {
	stale := online(3, false)
	stale.Online = false
	unknown := PlayerBattery{ID: "b", Name: "Hall", Online: true}
	if due, _, next := crossings([]PlayerBattery{stale, unknown}, []int{25}, levelsSent{}); len(due) != 0 || len(next) != 0 {
		t.Fatal("alerted from a stale or missing level", due, next)
	}
}

// What was alerted is saved, so a new service on the same store does not repeat it.
func TestLevelAlertsSurviveARestart(t *testing.T) {
	now := &clock{now: at(12, 0)}
	s, repo := newService(t, &http.Client{}, now)
	s.ObservePlayers([]PlayerBattery{online(20, false)})
	got := s.checkLevels(t.Context(), sortedPlayers(s.battery.players), []int{25, 10})
	if len(got) != 1 || got[0].Body != "Mini is at 20% and not charging." || got[0].Event != EventBatteryLevel {
		t.Fatalf("first alert: %+v", got)
	}
	var saved levelsSent
	if json.Unmarshal(repo.settings[LevelsKey], &saved) != nil || len(saved["a"]) != 1 {
		t.Fatal("alerted levels not saved", string(repo.settings[LevelsKey]))
	}
	again, err := New(t.Context(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	again.ObservePlayers([]PlayerBattery{online(19, false)})
	if repeat := again.checkLevels(t.Context(), sortedPlayers(again.battery.players), []int{25, 10}); len(repeat) != 0 {
		t.Fatal("restart repeated an alert", repeat)
	}
}

func TestLevelsAreValidated(t *testing.T) {
	for _, levels := range [][]int{{0}, {100}, {10, 10}, {1, 2, 3, 4, 5, 6}} {
		settings := DefaultSettings()
		settings.Battery.Levels = levels
		if settings.Validate() == nil {
			t.Fatal("accepted levels", levels)
		}
	}
	settings := DefaultSettings()
	settings.Battery.Levels = nil
	if settings.Validate() != nil {
		t.Fatal("an empty list turns level alerts off")
	}
}

// A household that saved its settings before levels existed starts with the default levels.
func TestOlderSettingsGetDefaultLevels(t *testing.T) {
	s, repo := newService(t, &http.Client{}, &clock{now: at(12, 0)})
	repo.settings[SettingsKey] = json.RawMessage(`{"quiet_start":22,"quiet_end":6,"battery":{"enabled":true,"threshold":20,"evening":1140,"morning":420}}`)
	again, err := New(t.Context(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings(); got.QuietStart != 22 || got.Battery.Threshold != 20 || len(got.Battery.Levels) != 3 {
		t.Fatalf("%+v", got)
	}
}
