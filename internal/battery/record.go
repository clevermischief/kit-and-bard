package battery

import "time"

// The forecast's track record: replay the player's own log as if it were live and
// compare each forecast with what then happened. For each past charge, at 10 and 30 minutes
// in, the full time from only what was known then; for each listen, the level 45 minutes
// later. Nothing extra is stored: the log already holds both sides.

const (
	// ChargeTolerance and LevelTolerance are "close enough" for a forecast to count as right.
	ChargeTolerance = 15.0 // minutes
	LevelTolerance  = 5.0  // points
	// RecordSize forecasts in a row inside the tolerance make the forecast validated.
	RecordSize = 5
	// listenAhead is how far ahead a listening check looks.
	listenAhead = 45 * time.Minute
	// minCharge is the least rise a charge needs to be checked.
	minCharge = 20.0
)

// ForecastCheck is one replayed forecast: made At, off by Off (minutes for a charge, points for a
// listen; positive is later or higher than happened), and whether the outcome fell inside
// its range. Prior is the same forecast from the assumed rates alone.
type ForecastCheck struct {
	At     int64   `json:"at"`
	Off    float64 `json:"off"`
	Inside bool    `json:"inside"`
	Prior  float64 `json:"-"`
}

func until(samples []BatterySample, cutoff int64) []BatterySample {
	out := make([]BatterySample, 0, len(samples))
	for _, s := range samples {
		if s.BatteryAt > 0 && s.BatteryAt <= cutoff {
			out = append(out, s)
		}
	}
	return out
}

func playsUntil(plays []Listening, cutoff int64) []Listening {
	var out []Listening
	for _, p := range plays {
		if p.Start < cutoff {
			out = append(out, Listening{Start: p.Start, End: min(p.End, cutoff)})
		}
	}
	return out
}

// charges are runs of charging readings that rose minCharge points or more, as index pairs.
func charges(ps []point) [][2]int {
	var out [][2]int
	for i := 0; i < len(ps); i++ {
		if !ps[i].charge {
			continue
		}
		j := i
		for j+1 < len(ps) && ps[j+1].charge && ps[j+1].at-ps[j].at <= joinGap.Milliseconds() {
			j++
		}
		if ps[j].level-ps[i].level >= minCharge {
			out = append(out, [2]int{i, j})
		}
		i = j
	}
	return out
}

// ChargeChecks replays every past charge, oldest first.
func ChargeChecks(samples []BatterySample, plays []Listening) []ForecastCheck {
	var out []ForecastCheck
	ps := points(samples)
	for _, c := range charges(ps) {
		start := ps[c[0]].at
		// Full, or where this charge stopped if it was unplugged sooner.
		target := min(FullLevel(until(samples, start)), ps[c[1]].level)
		full := int64(0)
		for _, x := range ps[c[0] : c[1]+1] {
			if x.level >= target {
				full = x.at
				break
			}
		}
		for _, minutes := range []int64{10, 30} {
			if cutoff := start + minutes*time.Minute.Milliseconds(); full > cutoff {
				if check, ok := chargeCheck(samples, plays, cutoff, target, full); ok {
					out = append(out, check)
				}
			}
		}
	}
	return out
}

func chargeCheck(samples []BatterySample, plays []Listening, cutoff int64, target float64, full int64) (ForecastCheck, bool) {
	known := until(samples, cutoff)
	ps := points(known)
	if len(ps) == 0 {
		return ForecastCheck{}, false
	}
	now := ps[len(ps)-1]
	state := State{Charging: true}
	start := Now{At: now.at, Level: now.level, Target: target}
	if live, ok := LiveRate(known, true); ok {
		start.Live = &live
	}
	f := Predict(Fit(Windows(known, playsUntil(plays, cutoff))), state, start)
	prior := Predict(Fit(nil), state, Now{At: now.at, Level: now.level, Target: target})
	return ForecastCheck{At: now.at, Off: float64(f.Ends.At-full) / 60000, Prior: float64(prior.Ends.At-full) / 60000,
		Inside: full >= f.Ends.Earliest && full <= f.Ends.Latest}, true
}

func playingAt(plays []Listening, at int64) bool {
	for _, p := range plays {
		if at >= p.Start && at < p.End {
			return true
		}
	}
	return false
}

// ListenChecks replays listening at most every 30 minutes, oldest first: the level
// listenAhead later, for listens that went on that long with readings throughout.
func ListenChecks(samples []BatterySample, plays []Listening) []ForecastCheck {
	var out []ForecastCheck
	ps := points(samples)
	ahead := listenAhead.Milliseconds()
	next := int64(0)
	for i, x := range ps {
		if x.charge || x.at < next || !playingAt(plays, x.at) || !playingAt(plays, x.at+ahead-60000) {
			continue
		}
		j := i
		for j+1 < len(ps) && !ps[j+1].charge && ps[j+1].at-ps[j].at <= MaxStep.Milliseconds() && ps[j].at < x.at+ahead {
			j++
		}
		if ps[j].at < x.at+ahead-5*60000 {
			continue
		}
		out = append(out, listenCheck(samples, plays, x, ps[j]))
		next = x.at + 30*time.Minute.Milliseconds()
	}
	return out
}

func listenCheck(samples []BatterySample, plays []Listening, x, then point) ForecastCheck {
	known := until(samples, x.at)
	state := State{Playing: true, Volume: 0.5}
	if ps := points(known); len(ps) > 0 && ps[len(ps)-1].volume >= 0 {
		state.Volume = ps[len(ps)-1].volume
	}
	start := Now{At: x.at, Level: x.level}
	if live, ok := LiveRate(known, false); ok {
		start.Live = &live
	}
	f := Predict(Fit(Windows(known, playsUntil(plays, x.at))), state, start)
	prior := Predict(Fit(nil), state, Now{At: x.at, Level: x.level})
	mid, fast, slow := LevelAt(f.Mid, then.at), LevelAt(f.Fast, then.at), LevelAt(f.Slow, then.at)
	return ForecastCheck{At: x.at, Off: mid - then.level, Prior: LevelAt(prior.Mid, then.at) - then.level,
		Inside: then.level >= min(fast, slow)-1 && then.level <= max(fast, slow)+1}
}

// LevelAt reads a path at a time, in a straight line between its points.
func LevelAt(path []PathPoint, at int64) float64 {
	for i := 1; i < len(path); i++ {
		if path[i].At >= at {
			a, b := path[i-1], path[i]
			if b.At == a.At {
				return b.Level
			}
			return a.Level + (b.Level-a.Level)*float64(at-a.At)/float64(b.At-a.At)
		}
	}
	return path[len(path)-1].Level
}
