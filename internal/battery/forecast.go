package battery

import "math"

// Forecast is the battery ahead: while charging, until full; while playing, until
// empty, assuming it keeps playing as it is now. Mid is the likely path; Fast and Slow bound
// it. Ticks are the times the likely path crosses 25, 50 and 75%.
type Forecast struct {
	Kind   string      `json:"kind"` // "charging" or "playing"
	From   int64       `json:"from"`
	Level  float64     `json:"level"`
	Target float64     `json:"target"` // full (the highest this player charges to) or 0
	Ends   Span        `json:"ends"`   // when it reaches Target: likely, earliest, latest
	Ticks  []Tick      `json:"ticks"`
	Mid    []PathPoint `json:"mid"`
	Fast   []PathPoint `json:"fast"`
	Slow   []PathPoint `json:"slow"`
	// Learned is true when this player's own evidence, not the assumed rates, carries it.
	Learned bool `json:"learned"`
	// Live is the share of the rate taken from the readings of the charge or listen under way.
	Live float64 `json:"live"`
}

// Span is a likely time and its range, Unix ms.
type Span struct {
	At       int64 `json:"at"`
	Earliest int64 `json:"earliest"`
	Latest   int64 `json:"latest"`
}

// Tick is when the likely path reaches a level.
type Tick struct {
	Level int   `json:"level"`
	At    int64 `json:"at"`
}

// PathPoint is one point of a path.
type PathPoint struct {
	At    int64   `json:"at"`
	Level float64 `json:"level"`
}

const (
	// liveHalf: after this long, the charge or listen under way counts as much as the model.
	liveHalf = 20.0 // minutes
	// band is the z-score of the range (about 80% of outcomes inside).
	band = 1.28
	// slowest is the least change per hour a path may take, so a path always ends.
	slowest     = 0.5
	maxHorizonH = 48.0
	// LearnedChargeHours and LearnedPlayHours of own evidence make a forecast "learned".
	LearnedChargeHours = 2.0
	LearnedPlayHours   = 3.0
)

// Live is the rate seen over the charge or listen under way: points per hour over minutes.
type Live struct {
	Rate     float64
	Minutes  float64
	From, To float64 // the levels it covered, first and newest reading
}

// LiveRate fits a line through the readings since the state last changed (the session under
// way), ending at the newest reading. ok is false with under ten minutes.
func LiveRate(samples []BatterySample, charging bool) (Live, bool) {
	ps := points(samples)
	end := len(ps) - 1
	if end < 1 || ps[end].charge != charging {
		return Live{}, false
	}
	start := end
	for start > 0 && ps[start-1].charge == charging && ps[start].at-ps[start-1].at <= joinGap.Milliseconds() {
		start--
	}
	span := float64(ps[end].at-ps[start].at) / 60000
	if span < 10 {
		return Live{}, false
	}
	var st, sl, stt, stl float64
	n := float64(end - start + 1)
	for _, p := range ps[start : end+1] {
		t := hours(p.at - ps[start].at)
		st, sl, stt, stl = st+t, sl+p.level, stt+t*t, stl+t*p.level
	}
	den := n*stt - st*st
	if den <= 0 {
		return Live{}, false
	}
	return Live{Rate: (n*stl - st*sl) / den, Minutes: span, From: ps[start].level, To: ps[end].level}, true
}

// Now is where a forecast starts: the newest reading, the level a charge stops at, and the
// rate seen over the charge or listen under way, if any.
type Now struct {
	At            int64
	Level, Target float64
	Live          *Live
}

// Predict walks the model from the level now to the target, one point at a time.
func Predict(m Model, s State, n Now) Forecast {
	level, now, target, live := n.Level, n.At, n.Target, n.Live
	f := Forecast{Kind: "playing", From: now, Level: level, Target: 0}
	if s.Charging {
		f.Kind, f.Target = "charging", target
	}
	f.Learned = m.ChargeHours >= LearnedChargeHours && s.Charging || m.PlayHours >= LearnedPlayHours && !s.Charging
	factor, narrow := 1.0, 1.0
	if live != nil && live.Minutes > 0 {
		if expected := m.over(s, live.From, live.To); expected != 0 && live.Rate*expected > 0 {
			// This charge or listen runs faster or slower than usual over the same levels
			// (another charger, a card playing while it charges): scale the rates by that.
			f.Live = live.Minutes / (live.Minutes + liveHalf)
			factor = 1 + f.Live*(min(max(live.Rate/expected, 0.3), 3)-1)
			narrow = 1 - f.Live*0.5
		}
	}
	// The range is multiplicative: a charger or a listen runs some share faster or slower, so
	// the slow path never stalls at zero the way a fixed number of points per hour would.
	rate := func(at float64, z float64) float64 {
		mid, spread := m.Rate(s, at)
		r := mid * factor
		if r != 0 {
			r *= math.Exp(z * spread * narrow / math.Abs(r))
		}
		if s.Charging {
			return max(r, slowest)
		}
		return min(r, -slowest)
	}
	var midEnd, fastEnd, slowEnd int64
	f.Mid, midEnd, f.Ticks = walk(level, f.Target, now, func(at float64) float64 { return rate(at, 0) }, true)
	f.Fast, fastEnd, _ = walk(level, f.Target, now, func(at float64) float64 { return rate(at, band) }, false)
	f.Slow, slowEnd, _ = walk(level, f.Target, now, func(at float64) float64 { return rate(at, -band) }, false)
	if f.Ticks == nil {
		f.Ticks = []Tick{}
	}
	f.Ends = Span{At: midEnd, Earliest: min(fastEnd, slowEnd), Latest: max(fastEnd, slowEnd)}
	return f
}

func walk(level, target float64, now int64, rate func(float64) float64, ticks bool) ([]PathPoint, int64, []Tick) {
	path := []PathPoint{{At: now, Level: level}}
	var marks []Tick
	at, elapsed := level, 0.0
	up := target > level
	for (up && at < target || !up && at > target) && elapsed < maxHorizonH {
		step := math.Min(1, math.Abs(target-at))
		next := at + step
		if !up {
			next = at - step
		}
		r := rate((at + next) / 2)
		elapsed += step / math.Abs(r)
		at = next
		ms := now + int64(elapsed*3_600_000)
		path = append(path, PathPoint{At: ms, Level: at})
		if ticks && math.Mod(at, 25) == 0 && at > 0 && at < 100 {
			marks = append(marks, Tick{Level: int(at), At: ms})
		}
	}
	return path, path[len(path)-1].At, marks
}

// FullLevel is where this player's charges stop: the median of the highest reading of each
// charge that got to 95% or more; 100 before any such charge. A charger topping up a full
// battery reads 97 on some players, never 100.
func FullLevel(samples []BatterySample) float64 {
	var peaks []float64
	peak, charging := 0.0, false
	var last int64
	for _, p := range points(samples) {
		if charging && (!p.charge || p.at-last > joinGap.Milliseconds()) {
			if peak >= 95 {
				peaks = append(peaks, peak)
			}
			peak, charging = 0, false
		}
		if p.charge {
			peak, charging, last = max(peak, p.level), true, p.at
		}
	}
	if charging && peak >= 95 {
		peaks = append(peaks, peak)
	}
	if len(peaks) == 0 {
		return 100
	}
	return percentile(peaks, 0.5)
}

// over is the model's average rate between two levels, in the state given: the time it
// expects to take, one point at a time. 0 when the levels are equal.
func (m Model) over(s State, from, to float64) float64 {
	if from == to {
		mid, _ := m.Rate(s, from)
		return mid
	}
	lo, hi := min(from, to), max(from, to)
	var h float64
	for at := lo; at < hi; at++ {
		mid, _ := m.Rate(s, at+0.5)
		if mid == 0 {
			return 0
		}
		h += math.Min(1, hi-at) / math.Abs(mid)
	}
	return (to - from) / h
}
