package streamwatch

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

type memory struct {
	mu     sync.Mutex
	values map[string]json.RawMessage
}

func (m *memory) Setting(_ context.Context, key string) (json.RawMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, found := m.values[key]
	return value, found, nil
}

func (m *memory) PutSetting(_ context.Context, key string, value json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

type sent struct {
	mu       sync.Mutex
	requests []actor.ControlRequest
	done     chan struct{}
}

func (s *sent) command(_ context.Context, _ string, request actor.ControlRequest) error {
	s.mu.Lock()
	s.requests = append(s.requests, request)
	s.mu.Unlock()
	s.done <- struct{}{}
	return nil
}

func fixture(t *testing.T, now *time.Time) (*Limits, *sent, *memory) {
	t.Helper()
	repository := &memory{values: map[string]json.RawMessage{}}
	commands := &sent{done: make(chan struct{}, 8)}
	service, err := NewLimits(t.Context(), LimitOptions{Repository: repository, Commands: commands.command, Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatal(err)
	}
	return service, commands, repository
}

func wait(t *testing.T, commands *sent) actor.ControlRequest {
	t.Helper()
	select {
	case <-commands.done:
	case <-time.After(2 * time.Second):
		t.Fatal("no command sent")
	}
	commands.mu.Lock()
	defer commands.mu.Unlock()
	return commands.requests[len(commands.requests)-1]
}

func TestLimitIsStoredValidatedAndReloaded(t *testing.T) {
	now := time.Unix(1800000000, 0)
	service, _, repository := fixture(t, &now)
	for _, minutes := range []int{4, 241, -1} {
		if err := service.SetLimit(t.Context(), "CardA", minutes); err == nil {
			t.Fatalf("limit %d accepted", minutes)
		}
	}
	if err := service.SetLimit(t.Context(), "bad/id", 30); err == nil {
		t.Fatal("invalid card accepted")
	}
	if err := service.SetLimit(t.Context(), "CardA", 30); err != nil || service.Limit("CardA") != 30 {
		t.Fatal("limit not set", err)
	}
	reloaded, err := NewLimits(t.Context(), LimitOptions{Repository: repository, Commands: func(context.Context, string, actor.ControlRequest) error { return nil }, Now: time.Now})
	if err != nil || reloaded.Limit("CardA") != 30 {
		t.Fatal("limit not reloaded")
	}
	if err := service.SetLimit(t.Context(), "CardA", 0); err != nil || service.Limit("CardA") != 0 {
		t.Fatal("limit not removed")
	}
}

func TestObserveSetsSleepTimerOncePerSession(t *testing.T) {
	now := time.Unix(1800000000, 0)
	service, commands, _ := fixture(t, &now)
	if err := service.SetLimit(t.Context(), "CardA", 30); err != nil {
		t.Fatal(err)
	}
	started := now
	player := Observation{PlayerID: "p1", CardID: "CardA", Revision: "rev", Online: true, Stream: true, StreamingSince: started}
	now = now.Add(2 * time.Minute)
	service.Observe(t.Context(), []Observation{player})
	request := wait(t, commands)
	if request.Action != "sleep_timer" || request.Revision != "rev" || request.Seconds == nil || *request.Seconds != 28*60 {
		t.Fatalf("request = %+v", request)
	}
	// A new track restarts the player's streaming clock but not the card's session.
	player.StreamingSince = now
	now = now.Add(time.Minute)
	service.Observe(t.Context(), []Observation{player})
	select {
	case <-commands.done:
		t.Fatal("limit applied twice in one session")
	case <-time.After(50 * time.Millisecond):
	}
	// Played again after a long stop: a new session and a fresh limit.
	player.Stream, player.StreamingSince = false, time.Time{}
	service.Observe(t.Context(), []Observation{player})
	now = now.Add(10 * time.Minute)
	player.Stream, player.StreamingSince = true, now
	service.Observe(t.Context(), []Observation{player})
	if request := wait(t, commands); *request.Seconds != 30*60 {
		t.Fatalf("new session left = %d", *request.Seconds)
	}
}

func TestObserveKeepsShorterTimerAndIgnoresUnlimitedCards(t *testing.T) {
	now := time.Unix(1800000000, 0)
	service, commands, _ := fixture(t, &now)
	if err := service.SetLimit(t.Context(), "CardA", 30); err != nil {
		t.Fatal(err)
	}
	service.Observe(t.Context(), []Observation{
		{PlayerID: "p1", CardID: "CardA", Revision: "rev", Online: true, Stream: true, StreamingSince: now, SleepActive: true, SleepSeconds: 600},
		{PlayerID: "p2", CardID: "CardB", Revision: "rev", Online: true, Stream: true, StreamingSince: now},
		{PlayerID: "p3", CardID: "CardA", Revision: "", Online: true, Stream: true, StreamingSince: now},
	})
	select {
	case <-commands.done:
		t.Fatal("command sent for a shorter timer, an unlimited card or an uncontrollable player")
	case <-time.After(50 * time.Millisecond):
	}
}
