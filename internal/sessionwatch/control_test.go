package sessionwatch

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/services"
)

// controlled is a fixture whose player plays part 2 of a session that takes every command.
func controlled(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.on("2", "r1")
	f.hears(2, "2", 30*time.Second)
	f.services.sessions[0].Controls = []string{"play", "pause", "skip", "previous", "next", "rate"}
	f.round(t.Context())
	return f
}

func TestACommandGoesToTheSessionOnThePlayersTile(t *testing.T) {
	f := controlled(t)
	if _, err := f.Command(t.Context(), player, services.Command{Name: services.ControlNext}); err != nil {
		t.Fatal(err)
	}
	same(t, "sent", f.services.commands, []string{"4 s1 next"})
	// The service is read again at once: a command's answer says nothing of where it went.
	select {
	case <-f.wake:
	default:
		t.Fatal("the service was not read again after a command")
	}
}

func TestOnlyACommandTheSessionListsIsSent(t *testing.T) {
	f := controlled(t)
	f.services.sessions[0].Controls = []string{"play", "pause", "previous", "next"} // a song
	f.round(t.Context())
	for _, attempt := range []struct{ player, name string }{{player, services.ControlSkip}, {player, services.ControlRate}, {"player2", services.ControlNext}} {
		if _, err := f.Command(t.Context(), attempt.player, services.Command{Name: attempt.name, Seconds: 30, Rate: 1.5}); !errors.Is(err, ErrNotOffered) {
			t.Fatalf("%v was sent: %v", attempt, err)
		}
	}
	// A key without the grant sees no controls at all.
	f.services.sessions[0].Controls = nil
	f.round(t.Context())
	if _, err := f.Command(t.Context(), player, services.Command{Name: services.ControlNext}); !errors.Is(err, ErrNotOffered) {
		t.Fatal(err)
	}
	if len(f.services.commands) != 0 {
		t.Fatalf("sent %v", f.services.commands)
	}
}

func TestSpeedsComeFromWhatThePlayerLastOffered(t *testing.T) {
	f := controlled(t)
	got := f.Get(player, card, "ch2", "t2")
	if choices := got.RateChoices(); !slices.Equal(choices, []float64{0.75, 1, 1.25, 1.5, 2}) {
		t.Fatalf("before any answer: %v", choices)
	}
	f.services.speeds = services.Speeds{Rate: 1.25, Min: 0.5, Max: 3, Step: 0.25}
	redraws := f.redraws
	if _, err := f.Command(t.Context(), player, services.Command{Name: services.ControlRate, Rate: 1.25}); err != nil || f.redraws != redraws+1 {
		t.Fatal(err, f.redraws)
	}
	got = f.Get(player, card, "ch2", "t2")
	got.Rate = 1.25
	if choices := got.RateChoices(); !slices.Equal(choices, []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3}) {
		t.Fatalf("from a range: %v", choices)
	}
	got.Speeds = &services.Speeds{Rate: 1.15, Rates: []float64{2, 1}}
	got.Rate = 1.15
	if choices := got.RateChoices(); !slices.Equal(choices, []float64{1, 1.15, 2}) {
		t.Fatalf("from a list, with the speed it plays at: %v", choices)
	}
	// A session that ends takes what its player offered with it.
	f.services.sessions = nil
	f.round(t.Context())
	if len(f.speeds) != 0 {
		t.Fatalf("kept %v", f.speeds)
	}
}

func TestARefusedCommandIsTheServicesAnswer(t *testing.T) {
	f := controlled(t)
	f.services.commandErr = services.Failure{Code: services.FailUnsupported}
	if _, err := f.Command(t.Context(), player, services.Command{Name: services.ControlRate, Rate: 2}); !errors.Is(err, f.services.commandErr) {
		t.Fatal(err)
	}
	if len(f.speeds) != 0 {
		t.Fatal("a refused speed was kept")
	}
}
