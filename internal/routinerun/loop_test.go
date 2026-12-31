package routinerun

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/routines"
)

func TestLoopRunsRequestsAndStops(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepVolume, Level: 3},
		routines.Step{Type: routines.StepWait, Seconds: 600}, routines.Step{Type: routines.StepWait, Seconds: 600}, routines.Step{Type: routines.StepWait, Seconds: 600}))
	h.now = h.now.Add(-time.Hour) // nothing scheduled is due
	if _, err := h.r.RunNow(t.Context(), 1, "p1"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("request before the loop: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- h.r.Run(ctx) }()
	h.r.Observe([]actor.Snapshot{{Player: actor.Identity{ID: "p1"}, Connection: "online", ControlRevision: "r", VolumeStep: new(int64(8))}})
	var id int64
	var err error
	for range 100 { // the loop may not have marked itself running yet
		if id, err = h.r.RunNow(t.Context(), 1, "p1"); !errors.Is(err, ErrNotRunning) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	select {
	case request := <-h.sent:
		if request.Action != actor.ActionVolumeSet {
			t.Fatalf("request %+v", request)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no command")
	}
	if err := h.r.Skip(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	h.r.Parent(t.Context(), "p1", "stop") // no run left: nothing happens
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if run := h.store.run(id); run.Status != routines.StatusCancelled {
		t.Fatalf("run %+v", run)
	}
	if err := h.r.Cancel(t.Context(), id); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("request after the loop: %v", err)
	}
}
