package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

func TestExtendedCommandParametersAreStrictAndForwarded(t *testing.T) {
	var calls []actor.ControlRequest
	f, _ := commandFixture(t, "none", commandFunc(func(_ context.Context, _ string, request actor.ControlRequest) error {
		calls = append(calls, request)
		return nil
	}))
	for _, params := range []string{
		`"action":"sleep_timer"`, `"action":"sleep_timer","seconds":-1`, `"action":"sleep_timer","seconds":43201`,
		`"action":"sleep_timer","seconds":1.5`, `"action":"sleep_timer","seconds":"900"`,
		`"action":"pause","seconds":900`, `"action":"night_light"`,
		`"action":"night_light","color":{"r":256,"g":0,"b":0}`, `"action":"night_light","color":{"r":-1}`,
		`"action":"night_light","color":{"r":1,"g":2,"b":3,"extra":4}`, `"action":"night_light","color":{"r":1},"seconds":900`,
	} {
		body := `{` + params + `,"control_revision":"` + strings.Repeat("a", 64) + `"}`
		if w := f.request(t, "POST", "/api/v1/players/invented/commands", body); w.Code != 400 {
			t.Fatal("invalid extended parameters admitted")
		}
	}
	if len(calls) != 0 {
		t.Fatal("invalid request dispatched")
	}
	for _, params := range []string{`"action":"sleep_timer","seconds":900`, `"action":"sleep_timer","seconds":0`, `"action":"night_light","color":{"r":255,"g":176,"b":64}`} {
		body := `{` + params + `,"control_revision":"` + strings.Repeat("a", 64) + `"}`
		if w := f.request(t, "POST", "/api/v1/players/invented/commands", body); w.Code != 202 {
			t.Fatal("valid extended parameters rejected")
		}
	}
	if len(calls) != 3 || *calls[0].Seconds != 900 || *calls[1].Seconds != 0 || calls[2].Color.Green != 176 {
		t.Fatal("parameters changed at HTTP boundary")
	}
}

func TestSleepAndLightOverLocalWSSNeverInventCompletion(t *testing.T) {
	var pool *actor.Pool
	f, events := commandFixture(t, "none", commandFunc(func(ctx context.Context, id string, request actor.ControlRequest) error {
		return pool.Command(ctx, id, request)
	}))
	pool, broker, commands := commandBrokerPool(t, f, events)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); pool.Run(ctx) }()
	defer func() { cancel(); <-done }()
	takeBrokerCommand(t, ctx, commands)
	takeBrokerCommand(t, ctx, commands)
	broker.Publish("device/invented/data/status", []byte(`{"status":{"productType":"v3","activeCard":"CardA","cardInserted":1,"playingStatus":5}}`))
	view := awaitControlView(t, ctx, events, "playing")
	seconds := int64(900)
	body, err := json.Marshal(PlayerCommandRequest{Action: "sleep_timer", Revision: view.ControlRevision, Seconds: &seconds})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", string(body)); w.Code != 202 {
		t.Fatal("sleep request failed")
	}
	command := takeBrokerCommand(t, ctx, commands)
	if !strings.HasSuffix(command.topic, "/sleep-timer/set") || command.body != `{"seconds":900}` {
		t.Fatal("wrong sleep payload")
	}
	takeBrokerCommand(t, ctx, commands)
	if events.Current().Players[0].SleepTimerActive != nil {
		t.Fatal("handoff invented a running timer")
	}
	broker.Publish("device/invented/data/events", []byte(`{"sleepTimerActive":true,"sleepTimerSeconds":899}`))
	view = awaitSleepReport(t, ctx, events)
	body, err = json.Marshal(PlayerCommandRequest{Action: "night_light", Revision: view.ControlRevision, Color: &actor.LightColor{Red: 255, Green: 176, Blue: 64}})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", string(body)); w.Code != 202 {
		t.Fatal("light request failed")
	}
	command = takeBrokerCommand(t, ctx, commands)
	if !strings.HasSuffix(command.topic, "/ambients/set") || command.body != `{"r":255,"g":176,"b":64}` {
		t.Fatal("wrong light payload")
	}
	if events.Current().Players[0].ControlRevision != view.ControlRevision {
		t.Fatal("light handoff invented a data report")
	}
}

func awaitSleepReport(t *testing.T, ctx context.Context, events *PlayerEvents) PlayerView {
	t.Helper()
	for {
		view := events.Current().Players[0]
		if view.SleepTimerSeconds != nil && *view.SleepTimerSeconds == 899 {
			return view
		}
		if waitPlayerTest(ctx, time.Millisecond) != nil {
			t.Fatal("timer report not projected")
		}
	}
}
