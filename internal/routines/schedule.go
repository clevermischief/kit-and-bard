package routines

import (
	"sort"
	"time"
)

// StartWindow is how long a start time stays due, and so how long a scheduled run waits
// for an asleep player. A restart within it still starts the run (the slot is claimed once).
const StartWindow = 30 * time.Minute

// Slot is one scheduled start of a routine on one day.
type Slot struct {
	Key   string    // "YYYY-MM-DD HH:MM" in the schedule's timezone; unique per routine and player
	Start time.Time // when it starts
}

// Due returns the start times of def that are due at now: started, and less than
// StartWindow ago. A clock time skipped by a daylight-saving change does not run; a time
// repeated in autumn has one key, so it runs once.
func Due(def Definition, now time.Time, loc *time.Location) []Slot {
	if !def.Enabled || !validDays(def.Days) {
		return nil
	}
	local := now.In(loc)
	var out []Slot
	// A start just before midnight may still be due just after it.
	for _, day := range []time.Time{local.AddDate(0, 0, -1), local} {
		out = append(out, dueOn(def, day, now, loc)...)
	}
	return out
}

func dueOn(def Definition, day, now time.Time, loc *time.Location) []Slot {
	weekday := (int(day.Weekday()) + 6) % 7 // Monday first
	if def.Days[weekday] != '1' {
		return nil
	}
	var out []Slot
	for _, at := range def.Times {
		start, ok := StartOn(day, at, loc)
		if !ok || now.Before(start) || !now.Before(start.Add(StartWindow)) {
			continue
		}
		out = append(out, Slot{Key: day.Format(time.DateOnly) + " " + at, Start: start})
	}
	return out
}

// StartOn is the instant of clock time at ("HH:MM") on day's date in loc; false when the
// time does not exist that day (spring daylight-saving gap).
func StartOn(day time.Time, at string, loc *time.Location) (time.Time, bool) {
	minute, ok := ParseClock(at)
	if !ok {
		return time.Time{}, false
	}
	y, m, d := day.In(loc).Date()
	start := time.Date(y, m, d, minute/60, minute%60, 0, 0, loc)
	if start.Hour() != minute/60 || start.Minute() != minute%60 {
		return time.Time{}, false
	}
	return start, true
}

// Candidate is a due start of one routine on one player.
type Candidate struct {
	RoutineID int64
	Slot      Slot
}

// Active describes the run already going on a player, if any.
type Active struct {
	RoutineID int64
	Scheduled bool
}

// Decision says what to do with one candidate.
type Decision struct {
	Candidate
	Outcome string // "start", "superseded" or "carry_on"
	Reason  string // for superseded: "same_minute" or "manual_run"
}

// Arbitrate applies the conflict rules to one player's due starts. The routine saved
// first (lowest ID) wins a same-minute clash; a run started by hand is never replaced by a
// scheduled start; the same routine already running carries on; otherwise the new start
// replaces the running routine.
func Arbitrate(candidates []Candidate, active *Active) []Decision {
	sorted := append([]Candidate(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Slot.Start.Equal(sorted[j].Slot.Start) {
			return sorted[i].Slot.Start.Before(sorted[j].Slot.Start)
		}
		return sorted[i].RoutineID < sorted[j].RoutineID
	})
	out := make([]Decision, 0, len(sorted))
	started := -1
	for _, c := range sorted {
		switch {
		case active != nil && active.RoutineID == c.RoutineID:
			out = append(out, Decision{Candidate: c, Outcome: "carry_on"})
		case started >= 0 && out[started].Slot.Start.Equal(c.Slot.Start):
			out = append(out, Decision{Candidate: c, Outcome: "superseded", Reason: "same_minute"})
		case active != nil && !active.Scheduled:
			out = append(out, Decision{Candidate: c, Outcome: "superseded", Reason: "manual_run"})
		default:
			// Several start times due in one check (after a restart): the newest wins.
			if started >= 0 {
				out[started].Outcome, out[started].Reason = "superseded", "newer_start"
			}
			started = len(out)
			out = append(out, Decision{Candidate: c, Outcome: "start"})
		}
	}
	return out
}
