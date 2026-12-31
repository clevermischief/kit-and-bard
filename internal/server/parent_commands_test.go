package server

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"kitandbard/internal/actor"
)

func TestParentCommandsReachRoutines(t *testing.T) {
	var mu sync.Mutex
	var heard []string
	result := error(nil)
	hook := func(_ context.Context, id, action string) {
		mu.Lock()
		defer mu.Unlock()
		heard = append(heard, id+":"+action)
	}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return result }),
		func(o *AccountOptions) { o.ParentCommand = hook })
	f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause"))
	result = actor.ErrControlChanged // refused before the broker: not reported
	f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("stop"))
	result = actor.ErrControlUncertain // may have reached the player: reported
	f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("resume"))
	idle := PlayerView{ID: "idle", ControlRevision: strings.Repeat("b", 64)} // not playing: skipped, still reported
	f.request(t, "POST", "/api/v1/players/pause-all", pauseBody(t, []PlayerView{idle}))
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"invented:pause", "invented:resume", "idle:pause_all"}; !slices.Equal(heard, want) {
		t.Fatalf("heard %v, want %v", heard, want)
	}
}
