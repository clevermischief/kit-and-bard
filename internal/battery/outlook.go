package battery

import (
	"math"
	"time"
)

// StaleAfter: a newest reading older than this is not a "now" to forecast from.
const StaleAfter = 15 * time.Minute

// Outlook is what the battery chart shows ahead of now for one player: the forecast,
// if there is one, and its track record on this player's own log.
type Outlook struct {
	// State is "charging" or "playing" with a forecast; otherwise "idle", "full", "stale"
	// (no reading lately) or "none" (no reading at all), and no forecast.
	State    string         `json:"state"`
	Forecast *Forecast      `json:"forecast"`
	Record   ForecastRecord `json:"record"`
}

// ForecastRecord is the latest replayed forecasts of the same kind, oldest first. Validated is true
// once the last RecordSize were all inside Tolerance (minutes for a charge, points for a
// listen); until then the forecast is labelled early.
type ForecastRecord struct {
	Checks    []ForecastCheck `json:"checks"`
	Tolerance float64         `json:"tolerance"`
	Validated bool            `json:"validated"`
}

// Situation is everything an outlook needs: the log (oldest first), History's plays, whether
// the player is playing now, and the time.
type Situation struct {
	Samples []BatterySample
	Plays   []Listening
	Playing bool
	Now     int64
}

// Look forecasts from the newest reading. A player that is charging is forecast to its usual
// full level; one that is playing, to empty, as if it keeps playing as it is now.
func Look(in Situation) Outlook {
	ps := points(in.Samples)
	if len(ps) == 0 {
		return Outlook{State: "none", Record: ForecastRecord{Checks: []ForecastCheck{}}}
	}
	last := ps[len(ps)-1]
	model := func() Model { return Fit(Windows(in.Samples, in.Plays)) }
	switch {
	case in.Now-last.at > StaleAfter.Milliseconds():
		return Outlook{State: "stale", Record: ForecastRecord{Checks: []ForecastCheck{}}}
	case last.charge:
		target := FullLevel(in.Samples)
		if last.level >= target {
			return Outlook{State: "full", Record: ForecastRecord{Checks: []ForecastCheck{}}}
		}
		start := Now{At: last.at, Level: last.level, Target: target}
		if live, ok := LiveRate(in.Samples, true); ok {
			start.Live = &live
		}
		f := Predict(model(), State{Charging: true}, start)
		return Outlook{State: "charging", Forecast: &f, Record: Track(ChargeChecks(in.Samples, in.Plays), ChargeTolerance)}
	case in.Playing:
		state := State{Playing: true, Volume: 0.5, Light: last.light, Streaming: last.stream, Bluetooth: last.blue}
		if last.volume >= 0 {
			state.Volume = last.volume
		}
		start := Now{At: last.at, Level: last.level}
		if live, ok := LiveRate(in.Samples, false); ok {
			start.Live = &live
		}
		f := Predict(model(), state, start)
		return Outlook{State: "playing", Forecast: &f, Record: Track(ListenChecks(in.Samples, in.Plays), LevelTolerance)}
	default:
		return Outlook{State: "idle", Record: ForecastRecord{Checks: []ForecastCheck{}}}
	}
}

// Track keeps the last RecordSize checks and whether all were inside tolerance.
func Track(checks []ForecastCheck, tolerance float64) ForecastRecord {
	checks = append([]ForecastCheck{}, checks[max(0, len(checks)-RecordSize):]...)
	r := ForecastRecord{Checks: checks, Tolerance: tolerance, Validated: len(checks) == RecordSize}
	for _, c := range checks {
		if math.Abs(c.Off) > tolerance {
			r.Validated = false
		}
	}
	return r
}
