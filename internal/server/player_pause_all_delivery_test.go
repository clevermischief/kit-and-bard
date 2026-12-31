package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

func TestPauseAllRechecksVisibilityBeforeQueuedDispatchAndContainsPanics(t *testing.T) {
	var events *PlayerEvents
	var hiddenCalls atomic.Int32
	players := []PlayerView{pausePlayer("first"), pausePlayer("one"), pausePlayer("two"), pausePlayer("three"), pausePlayer("hide-next")}
	f, events := commandFixture(t, "none", commandFunc(func(_ context.Context, id string, _ actor.ControlRequest) error {
		if id == "first" {
			events.Publish(PlayerList{Status: "ready", Players: players[:4]})
		}
		if id == "hide-next" {
			hiddenCalls.Add(1)
		}
		if id == "two" {
			panic("private-panic-value")
		}
		return nil
	}))
	events.Publish(PlayerList{Status: "ready", Players: players})
	w := f.request(t, "POST", "/api/v1/players/pause-all", pauseBody(t, players))
	results := pauseResults(t, w)
	if results[4].Status != "unavailable" || hiddenCalls.Load() != 0 {
		t.Fatal("hidden queued target was dispatched")
	}
	if results[2].Status != "unconfirmed" || strings.Contains(w.Body.String(), "private-panic-value") {
		t.Fatal("worker panic leaked or claimed completion")
	}
}

func TestPauseAllThroughLocalWSSUsesSinglePlayerGuard(t *testing.T) {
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
	broker.Publish("device/invented/data/status", []byte(`{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":5}}`))
	view := awaitControlView(t, ctx, events, "playing")
	body := pauseBody(t, []PlayerView{view, pausePlayer("hidden")})
	results := pauseResults(t, f.request(t, "POST", "/api/v1/players/pause-all", body))
	if results[0].Status != "sent" || results[1].Status != "unavailable" || events.Current().Players[0].Playback != "playing" {
		t.Fatal("batch skipped guard or claimed completion")
	}
	if command := takeBrokerCommand(t, ctx, commands); !strings.HasSuffix(command.topic, "/card/pause") {
		t.Fatal("wrong broker command")
	}
	takeBrokerCommand(t, ctx, commands)
	results = pauseResults(t, f.request(t, "POST", "/api/v1/players/pause-all", body))
	if results[0].Status != "sent" {
		t.Fatal("repeat pause-all before a report was refused")
	}
	takeBrokerCommand(t, ctx, commands)
	takeBrokerCommand(t, ctx, commands)
	broker.Publish("device/invented/data/events", []byte(`{"playbackStatus":"paused"}`))
	awaitControlView(t, ctx, events, "paused")
	if f.calls.Load() != 0 {
		t.Fatal("batch contacted real account endpoints")
	}
}
