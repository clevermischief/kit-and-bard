package routinerun

import (
	"context"
	"errors"
	"strconv"
	"time"

	"kitandbard/internal/routines"
)

// schedule starts the routines whose start time is due, by the conflict rules. Every
// due start time is decided once: started, superseded or passed over. The store's slot
// claim keeps that true across restarts.
func (r *Runner) schedule(ctx context.Context) {
	now := r.opts.Now()
	for key, start := range r.handled {
		if now.Sub(start) > routines.StartWindow {
			delete(r.handled, key)
		}
	}
	for player, candidates := range r.due(now) {
		var active *routines.Active
		if current := r.runs[player]; current != nil {
			active = &routines.Active{RoutineID: current.Run.RoutineID, Scheduled: current.Run.Scheduled}
		}
		for _, decision := range routines.Arbitrate(candidates, active) {
			if err := r.decide(ctx, player, decision); err != nil {
				r.opts.Logger.WarnContext(ctx, "routine start could not be saved", "error", err)
				continue // tried again on the next check
			}
			r.handled[slotKey(decision.RoutineID, player, decision.Slot.Key)] = decision.Slot.Start
		}
	}
}

// due lists each player's start times that are due and not decided yet.
func (r *Runner) due(now time.Time) map[string][]routines.Candidate {
	due := map[string][]routines.Candidate{}
	for _, rt := range r.routines {
		for _, slot := range routines.Due(rt.Definition, now, r.opts.Location()) {
			for _, player := range rt.Players {
				if _, done := r.handled[slotKey(rt.ID, player, slot.Key)]; !done {
					due[player] = append(due[player], routines.Candidate{RoutineID: rt.ID, Slot: slot})
				}
			}
		}
	}
	return due
}

func (r *Runner) decide(ctx context.Context, player string, d routines.Decision) error {
	rt, ok := r.routine(d.RoutineID)
	if !ok {
		return nil
	}
	switch d.Outcome {
	case "start":
		run := routines.NewRun(routines.Start{
			RoutineID: rt.ID, Name: rt.Name, Steps: rt.Steps, PlayerID: player,
			Slot: d.Slot.Key, SlotStart: d.Slot.Start, Scheduled: true,
		}, r.opts.Now())
		_, err := r.begin(ctx, run)
		return claimed(err)
	case "superseded":
		err := r.final(ctx, rt, player, d.Slot, ending{routines.StatusSuperseded, d.Reason})
		return claimed(err)
	default: // the same routine is already running there
		return claimed(r.final(ctx, rt, player, d.Slot, ending{routines.StatusSkipped, "already_running"}))
	}
}

// claimed treats a start time decided before a restart as done.
func claimed(err error) error {
	if errors.Is(err, routines.ErrClaimed) {
		return nil
	}
	return err
}

func slotKey(routine int64, player, slot string) string {
	return strconv.FormatInt(routine, 10) + "|" + player + "|" + slot
}
