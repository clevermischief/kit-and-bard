package actor

import (
	"errors"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestSleepAndLightPolicyRejectsInvalidParametersAndModels(t *testing.T) {
	seconds := int64(900)
	color := &LightColor{Red: 255, Green: 176, Blue: 64}
	view := controlProjection(controlState(t, time.Unix(1800000000, 0)), time.Unix(1800000000, 0), "local")
	request := ControlRequest{Action: "sleep_timer", Revision: view.ControlRevision, Seconds: &seconds}
	command, err := PlanControl(view, request)
	if err != nil || command.Name != "sleep-timer/set" {
		t.Fatal("fresh sleep timer rejected")
	}
	for _, model := range []string{"mini", "minie", "v2", "v4", "", "unknown"} {
		view.Player.Model, view.LightControllable = model, true // Even a forged capability cannot bypass the model gate.
		_, err := PlanControl(view, ControlRequest{Action: "night_light", Revision: view.ControlRevision, Color: color})
		if !errors.Is(err, ErrControlUnavailable) {
			t.Fatalf("light admitted on model %q", model)
		}
	}
	view.Player.Model = "v3"
	command, err = PlanControl(view, ControlRequest{Action: "night_light", Revision: view.ControlRevision, Color: color})
	if err != nil || command.Name != "ambients/set" {
		t.Fatal("v3 light rejected")
	}
	view.PlaybackControllable = false
	if _, err := PlanControl(view, request); !errors.Is(err, ErrControlUnavailable) {
		t.Fatal("alarm/stale playback timer admitted")
	}
	for _, invalid := range []ControlRequest{
		{Action: "sleep_timer"}, {Action: "night_light"}, {Action: "pause", Seconds: &seconds},
		{Action: "sleep_timer", Seconds: &seconds, Color: color}, {Action: "night_light", Color: &LightColor{Red: 256}},
		{Action: "night_light", Color: &LightColor{Blue: -1}},
	} {
		if ValidControlRequest(invalid) {
			t.Fatal("malformed command accepted")
		}
	}
	for _, value := range []int64{-1, 43201} {
		if ValidControlRequest(ControlRequest{Action: "sleep_timer", Seconds: &value}) {
			t.Fatal("timer bound bypassed")
		}
	}
}

func TestNightLightFollowsTheReportedModel(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := receive(t, New(Identity{ID: "invented"}), yoto.TopicStatus, `{"status":{"productType":"v3"}}`, at)
	if !controlProjection(state, at, "local").LightControllable {
		t.Fatal("fresh v3 light unavailable")
	}
	state = receive(t, state, yoto.TopicResponse, `{"status":{"ambient":"OK"}}`, at.Add(2*time.Minute))
	if !controlProjection(state, at.Add(2*time.Minute), "local").LightControllable {
		t.Fatal("quiet v3 lost its light")
	}
	state = receive(t, state, yoto.TopicStatus, `{"status":{"productType":"minie"}}`, at.Add(2*time.Minute+time.Second))
	if controlProjection(state, at.Add(2*time.Minute+time.Second), "local").LightControllable {
		t.Fatal("new model retained light capability")
	}
}
