package routinerun

import (
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/routines"
)

// The 19:30 slot expires at 20:00 even when a restart delayed discovery.
// Send the online observation first, as it can win the race with the timer.
func TestScheduledWakeDeadline(t *testing.T) {
	for _, tc := range []struct {
		name      string
		discovery time.Duration
		wake      time.Duration
		wantStart bool
	}{
		{"just before", 29 * time.Minute, 30*time.Minute - time.Second, true},
		{"exact deadline", 0, 30 * time.Minute, false},
		{"late discovery", 29 * time.Minute, 31 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := discoverSleepingPlayer(t, tc.discovery, tc.wake)
			if tc.wantStart {
				if got := h.command(); got.Action != actor.ActionVolumeSet || got.Level == nil || *got.Level != 5 {
					t.Fatalf("unexpected action before deadline: %+v", got)
				}
				return
			}
			run := h.store.run(1)
			if run.Status != routines.StatusSkipped || run.Detail != "player_off" || len(h.sent) != 0 {
				t.Fatalf("expired slot at %v: status %s, detail %q, sent %d commands", h.now, run.Status, run.Detail, len(h.sent))
			}
		})
	}
}

func discoverSleepingPlayer(t *testing.T, discovery, wake time.Duration) *harness {
	t.Helper()
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepVolume, Level: 5}))
	h.r.results = make(chan result, 1) // Let dispatch finish before checking for unexpected sends.
	slot := h.now
	h.now = slot.Add(discovery)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	waiting := h.store.run(1)
	deadline := time.Date(2026, 10, 30, 20, 0, 0, 0, time.UTC)
	if waiting.Status != routines.StatusWaiting || !waiting.WaitUntil.Equal(deadline) {
		t.Errorf("19:30 slot saved as %s until %v, want waiting until 20:00", waiting.Status, waiting.WaitUntil)
	}
	h.now = slot.Add(wake)
	h.player("p1", nil)
	h.r.observe(t.Context())
	h.r.work.Wait()
	return h
}
