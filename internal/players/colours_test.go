package players_test

import (
	"reflect"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
)

func TestColourPreferenceBroadcastDoesNotRenewHardwareEvidence(t *testing.T) {
	store, _ := database(t, t.TempDir())
	service, fleet := source(t, store)
	service.Update("ready", []actor.Snapshot{snapshot("a")})
	collection, err := service.Preferences(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	before := fleet.snapshots()[0]
	colour := "blue"
	_, err = service.SavePreferences(t.Context(), players.Change{Revision: collection.Revision,
		Players: []players.Preference{{ID: "a", ShellColour: &colour}}})
	if err != nil {
		t.Fatal(err)
	}
	after := fleet.snapshots()[0]
	if after.ShellColour != "blue" || !fleet.replace {
		t.Fatal("colour was not broadcast as a replacement")
	}
	after.ShellColour = before.ShellColour
	if !reflect.DeepEqual(before, after) {
		t.Fatal("colour update changed hardware evidence or command eligibility")
	}
	service.Update("ready", []actor.Snapshot{unknown("a")})
	if fleet.snapshots()[0].ShellColour != "blue" {
		t.Fatal("offline projection lost saved colour")
	}
}
