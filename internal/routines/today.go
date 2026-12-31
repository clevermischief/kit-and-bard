package routines

import (
	"sort"
	"time"
)

// What became of a start time that has no run.
const (
	PlanUpcoming = "upcoming" // later today
	PlanDue      = "due"      // started less than StartWindow ago; the runner picks it up
	PlanMissed   = "missed"   // passed without a run (the server was off)
)

// Planned is one of today's start times on a player. Status is a Plan constant, or the
// status of the run that claimed it (a skipped start time is a skipped run).
type Planned struct {
	RoutineID int64
	Name      string
	Slot      Slot
	Status    string
	RunID     int64
}

// Today lists the enabled routines' start times today on player, in the server timezone,
// earliest first, with the runs that claimed them.
func Today(all []Routine, player string, runs []Record, now time.Time, loc *time.Location) []Planned {
	day := now.In(loc)
	weekday := (int(day.Weekday()) + 6) % 7
	out := []Planned{}
	for _, rt := range all {
		if !rt.Enabled || !validDays(rt.Days) || rt.Days[weekday] != '1' || !assigned(rt.Players, player) {
			continue
		}
		for _, at := range rt.Times {
			start, ok := StartOn(day, at, loc)
			if !ok {
				continue
			}
			p := Planned{RoutineID: rt.ID, Name: rt.Name, Slot: Slot{Key: day.Format(time.DateOnly) + " " + at, Start: start}, Status: plan(start, now)}
			out = append(out, claim(p, player, runs))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Slot.Start.Equal(out[j].Slot.Start) {
			return out[i].Slot.Start.Before(out[j].Slot.Start)
		}
		return out[i].RoutineID < out[j].RoutineID
	})
	return out
}

// claim gives p the status of the run that claimed its start time, if any.
func claim(p Planned, player string, runs []Record) Planned {
	for _, record := range runs {
		if record.Run.RoutineID == p.RoutineID && record.Run.PlayerID == player && record.Run.Slot == p.Slot.Key {
			p.Status, p.RunID = string(record.Run.Status), record.ID
		}
	}
	return p
}

func plan(start, now time.Time) string {
	switch {
	case now.Before(start):
		return PlanUpcoming
	case now.Before(start.Add(StartWindow)):
		return PlanDue
	default:
		return PlanMissed
	}
}

func assigned(players []string, player string) bool {
	for _, p := range players {
		if p == player {
			return true
		}
	}
	return false
}
