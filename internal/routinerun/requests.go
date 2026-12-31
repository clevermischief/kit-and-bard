package routinerun

import (
	"context"
	"time"

	"kitandbard/internal/routines"
)

// Requests from the dashboard go through the loop, which owns the runs.

type request struct {
	kind      string // run_now, cancel, skip, skip_slot, parent
	routineID int64
	runID     int64
	player    string
	action    string
	slot      string
	reply     chan reply
}

type reply struct {
	runID int64
	err   error
}

// RunNow starts a routine by hand on one of its players and returns the run ID.
func (r *Runner) RunNow(ctx context.Context, routineID int64, player string) (int64, error) {
	return r.call(ctx, request{kind: "run_now", routineID: routineID, player: player})
}

// Cancel ends an active run.
func (r *Runner) Cancel(ctx context.Context, runID int64) error {
	_, err := r.call(ctx, request{kind: "cancel", runID: runID})
	return err
}

// Skip moves an active run on to its next step.
func (r *Runner) Skip(ctx context.Context, runID int64) error {
	_, err := r.call(ctx, request{kind: "skip", runID: runID})
	return err
}

// SkipSlot skips one of today's start times of a routine on a player before it runs.
func (r *Runner) SkipSlot(ctx context.Context, routineID int64, player, slot string) error {
	_, err := r.call(ctx, request{kind: "skip_slot", routineID: routineID, player: player, slot: slot})
	return err
}

// Parent reports a parent's dashboard command on a player: Stop and Pause all cancel its
// run, other commands are not the child's choice.
func (r *Runner) Parent(ctx context.Context, player, action string) {
	_, _ = r.call(ctx, request{kind: "parent", player: player, action: action})
}

func (r *Runner) call(ctx context.Context, req request) (int64, error) {
	if !r.running.Load() {
		return 0, ErrNotRunning
	}
	req.reply = make(chan reply, 1)
	select {
	case r.requests <- req:
	case <-r.done:
		return 0, ErrNotRunning
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case rep := <-req.reply:
		return rep.runID, rep.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (r *Runner) handle(ctx context.Context, req request) reply {
	switch req.kind {
	case "run_now":
		id, err := r.runNow(ctx, req.routineID, req.player)
		return reply{runID: id, err: err}
	case "skip_slot":
		return reply{err: r.skipSlot(ctx, req.routineID, req.player, req.slot)}
	case "parent":
		if record := r.runs[req.player]; record != nil {
			r.advance(ctx, record, routines.Input{Kind: routines.InputParent, Action: req.action})
		}
		return reply{}
	}
	for _, record := range r.runs {
		if record.ID != req.runID {
			continue
		}
		kind := routines.InputCancel
		if req.kind == "skip" {
			kind = routines.InputSkip
		}
		r.advance(ctx, record, routines.Input{Kind: kind})
		return reply{runID: record.ID}
	}
	return reply{err: routines.ErrNotFound}
}

func timeMilli(ms int64) time.Time { return time.UnixMilli(ms) }
