package routinerun

import (
	"context"
	"encoding/json"
	"time"

	"kitandbard/internal/routines"
)

// advance applies one input to an active run with the player's latest view.
func (r *Runner) advance(ctx context.Context, record *routines.Record, in routines.Input) {
	in.Player = r.player(record.Run.PlayerID)
	before := record.Run
	run, out := routines.Advance(record.Run, in, r.opts.Now())
	r.commit(ctx, record, before, run, out)
}

// commit saves a changed run, publishes a new status or step, sends the command and starts
// a chained routine.
func (r *Runner) commit(ctx context.Context, record *routines.Record, before, run routines.Run, out routines.Output) {
	now := r.opts.Now()
	record.Run = run
	if changed(before, run) {
		if err := r.opts.Store.SaveRoutineRun(ctx, *record, now); err != nil {
			r.opts.Logger.WarnContext(ctx, "routine run could not be saved", "error", err)
		}
		if before.Status != run.Status || before.Step != run.Step {
			r.publish(*record)
		}
	}
	if !run.Status.Active() {
		if r.runs[run.PlayerID] == record {
			delete(r.runs, run.PlayerID)
		}
		if out.Chain != 0 {
			r.chain(ctx, run, out.Chain)
		}
		return
	}
	if out.Command != nil {
		r.dispatch(ctx, *record, *out.Command)
	}
}

func changed(before, after routines.Run) bool {
	a, errA := json.Marshal(before)
	b, errB := json.Marshal(after)
	return errA != nil || errB != nil || string(a) != string(b)
}

func (r *Runner) publish(record routines.Record) {
	if r.opts.Publish == nil {
		return
	}
	run := record.Run
	r.opts.Publish(RoutineEvent{RunID: record.ID, RoutineID: run.RoutineID, PlayerID: run.PlayerID, Status: run.Status, Step: run.Step, Detail: run.Detail})
}

// begin saves a new run, ending the player's active run in the same transaction, and
// moves it on at once when its player is on.
func (r *Runner) begin(ctx context.Context, run routines.Run) (int64, error) {
	now := r.opts.Now()
	var ended []routines.Record
	current := r.runs[run.PlayerID]
	if current != nil && run.Status.Active() {
		ended = append(ended, routines.Record{ID: current.ID, Run: routines.Supersede(current.Run, now)})
	}
	id, err := r.opts.Store.StartRoutineRun(ctx, ended, run, now)
	if err != nil {
		return 0, err
	}
	if len(ended) > 0 {
		current.Run = ended[0].Run
		delete(r.runs, run.PlayerID)
		r.publish(*current)
	}
	record := &routines.Record{ID: id, Run: run, SavedAt: now}
	r.publish(*record)
	if run.Status.Active() {
		r.runs[run.PlayerID] = record
		r.advance(ctx, record, routines.Input{Kind: routines.InputTick})
	}
	return id, nil
}

// chain starts the routine a "run routine" step named, on the same player, one level
// deeper. A routine deleted meanwhile is logged and skipped.
func (r *Runner) chain(ctx context.Context, parent routines.Run, id int64) {
	rt, ok := r.routine(id)
	if !ok {
		r.opts.Logger.InfoContext(ctx, "chained routine no longer exists")
		return
	}
	run := routines.NewRun(routines.Start{RoutineID: rt.ID, Name: rt.Name, Steps: rt.Steps, PlayerID: parent.PlayerID,
		Scheduled: parent.Scheduled, Depth: parent.Depth + 1}, r.opts.Now())
	if _, err := r.begin(ctx, run); err != nil {
		r.opts.Logger.WarnContext(ctx, "chained routine could not start", "error", err)
	}
}

// runNow starts a routine by hand on one of its players. It replaces any run going there.
func (r *Runner) runNow(ctx context.Context, routineID int64, player string) (int64, error) {
	rt, ok := r.routine(routineID)
	if !ok {
		return 0, routines.ErrNotFound
	}
	assigned := false
	for _, p := range rt.Players {
		assigned = assigned || p == player
	}
	if !assigned {
		return 0, ErrNotAssigned
	}
	run := routines.NewRun(routines.Start{RoutineID: rt.ID, Name: rt.Name, Steps: rt.Steps, PlayerID: player}, r.opts.Now())
	return r.begin(ctx, run)
}

// ending is how a start time that does not run is recorded.
type ending struct {
	status routines.Status
	detail string
}

// final records a start time that does not run (superseded or passed over), so it is
// claimed and shows in the log.
func (r *Runner) final(ctx context.Context, rt routines.Routine, player string, slot routines.Slot, end ending) error {
	now := r.opts.Now()
	run := routines.NewRun(routines.Start{RoutineID: rt.ID, Name: rt.Name, Steps: rt.Steps, PlayerID: player, Slot: slot.Key, Scheduled: true}, now)
	run.Status, run.Detail, run.EndedAt, run.WaitUntil = end.status, end.detail, now, time.Time{}
	id, err := r.opts.Store.StartRoutineRun(ctx, nil, run, now)
	if err == nil {
		r.publish(routines.Record{ID: id, Run: run})
	}
	return err
}

// skipSlot records one of today's start times as skipped by a parent, before it runs.
func (r *Runner) skipSlot(ctx context.Context, routineID int64, player, key string) error {
	rt, ok := r.routine(routineID)
	if !ok {
		return routines.ErrNotFound
	}
	for _, p := range routines.Today([]routines.Routine{rt}, player, nil, r.opts.Now(), r.opts.Location()) {
		if p.Slot.Key != key {
			continue
		}
		if p.Status == routines.PlanMissed {
			return routines.ErrClaimed
		}
		if err := r.final(ctx, rt, player, p.Slot, ending{routines.StatusSkipped, "parent_skipped"}); err != nil {
			return err
		}
		r.handled[slotKey(rt.ID, player, key)] = p.Slot.Start
		return nil
	}
	return ErrNotAssigned
}
