package battery

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Listening is one observed play on a player, from History, in epoch milliseconds.
type Listening struct{ Start, End int64 }

// Rate is a discharge rate in percentage points per hour: the best fit and a likely range.
type Rate struct {
	Low  float64 `json:"low"`
	Mid  float64 `json:"mid"`
	High float64 `json:"high"`
}

// Estimate is what one player's own battery log says about its discharge. It is
// learned per player, inside the household, and never claims more than the
// integer-percent readings support: Confident is false until there is enough evidence.
type Estimate struct {
	Readings     int     `json:"readings"`
	Runs         int     `json:"runs"`          // unplugged, awake stretches long enough to use
	PlayingHours float64 `json:"playing_hours"` // observed listening inside those stretches
	AwakeHours   float64 `json:"awake_hours"`   // awake but not playing
	Playing      *Rate   `json:"playing"`
	Awake        *Rate   `json:"awake"`
	Asleep       *Rate   `json:"asleep"` // off or asleep between stretches
	AsleepSpans  int     `json:"asleep_spans"`
	Confident    bool    `json:"confident"`
}

const (
	// MaxStep joins readings into one awake stretch: status replies come every five minutes,
	// so one missed reply still counts as awake.
	MaxStep = 12 * time.Minute
	// MinRun drops shorter stretches: two integer readings carry about one point of error, so
	// a short stretch says almost nothing about the rate.
	MinRun = 20 * time.Minute
	// MinAsleep is the shortest unobserved span read as the player being off or asleep.
	MinAsleep = 2 * time.Hour
	// The listening estimate is confident only with this much evidence and a narrow range.
	MinPlayingHours = 3.0
	MinPlayingRuns  = 4
	MaxSpread       = 0.5 // (High-Low)/Mid
	minAsleepSpans  = 3
	resamples       = 400
)

type reading struct {
	at       int64
	level    float64
	charging bool
}

type stretch struct{ drop, playing, awake float64 }

// EstimateDischarge fits per-hour discharge while playing and while awake but idle, from unplugged
// stretches of readings, plus the overnight drain between stretches. Pure.
func EstimateDischarge(samples []BatterySample, plays []Listening) Estimate {
	readings := batteryReadings(samples)
	stretches, asleep := split(readings, plays)
	e := Estimate{Readings: len(readings), Runs: len(stretches)}
	playingRuns := 0
	for _, s := range stretches {
		e.PlayingHours += s.playing
		e.AwakeHours += s.awake
		if s.playing > 0 {
			playingRuns++
		}
	}
	e.Playing, e.Awake = fitRates(stretches)
	if len(asleep) >= minAsleepSpans {
		e.Asleep = &Rate{Low: percentile(asleep, 0.25), Mid: percentile(asleep, 0.5), High: percentile(asleep, 0.75)}
	}
	e.AsleepSpans = len(asleep)
	e.Confident = e.Playing != nil && e.PlayingHours >= MinPlayingHours && playingRuns >= MinPlayingRuns &&
		e.Playing.Mid > 0 && e.Playing.Low > 0 && (e.Playing.High-e.Playing.Low)/e.Playing.Mid <= MaxSpread
	return e
}

// ListeningLeft turns a battery level into hours of listening, shortest first.
func ListeningLeft(level int64, playing Rate) (shortest, longest float64) {
	if playing.High <= 0 || playing.Low <= 0 {
		return 0, 0
	}
	return float64(level) / playing.High, float64(level) / playing.Low
}

func batteryReadings(samples []BatterySample) []reading {
	result := make([]reading, 0, len(samples))
	for _, s := range samples {
		if s.Battery == nil || s.Charging == nil || s.BatteryAt <= 0 {
			continue
		}
		result = append(result, reading{at: s.BatteryAt, level: float64(*s.Battery), charging: *s.Charging})
	}
	slices.SortFunc(result, func(a, b reading) int { return cmp.Compare(a.at, b.at) })
	return slices.CompactFunc(result, func(a, b reading) bool { return a.at == b.at })
}

// split walks the readings once: unplugged readings close together form a stretch; a long
// unobserved span between two unplugged readings with no rise is an asleep span.
func split(readings []reading, plays []Listening) ([]stretch, []float64) {
	var stretches []stretch
	var asleep []float64
	start := -1
	for i := range readings {
		r := readings[i]
		if start >= 0 && joins(readings[i-1], r) {
			continue
		}
		if start >= 0 {
			stretches = appendStretch(stretches, readings[start], readings[i-1], plays)
			if rate, ok := asleepRate(readings[i-1], r); ok {
				asleep = append(asleep, rate)
			}
		}
		start = -1
		if !r.charging {
			start = i
		}
	}
	if start >= 0 {
		stretches = appendStretch(stretches, readings[start], readings[len(readings)-1], plays)
	}
	return stretches, asleep
}

// joins keeps a stretch going: still unplugged, soon after, and not risen by more than the
// one point integer readings can bounce.
func joins(previous, next reading) bool {
	return !next.charging && next.at-previous.at <= MaxStep.Milliseconds() && next.level <= previous.level+1
}

func appendStretch(stretches []stretch, first, last reading, plays []Listening) []stretch {
	if last.at-first.at < MinRun.Milliseconds() {
		return stretches
	}
	playing := overlap(first.at, last.at, plays)
	total := hours(last.at - first.at)
	return append(stretches, stretch{drop: first.level - last.level, playing: playing, awake: total - playing})
}

func asleepRate(last, next reading) (float64, bool) {
	gap := next.at - last.at
	if last.charging || next.charging || gap < MinAsleep.Milliseconds() || next.level > last.level {
		return 0, false
	}
	return (last.level - next.level) / hours(gap), true
}

func overlap(from, to int64, plays []Listening) float64 {
	var total int64
	for _, p := range plays {
		if start, end := max(from, p.Start), min(to, p.End); end > start {
			total += end - start
		}
	}
	return min(hours(total), hours(to-from))
}

func hours(ms int64) float64 { return float64(ms) / float64(time.Hour.Milliseconds()) }

// fitRates solves drop = playing*a + awake*b by least squares over the stretches, and takes the
// range from refits on stretches drawn again with replacement (a fixed seed keeps it pure).
func fitRates(stretches []stretch) (*Rate, *Rate) {
	a, b, okA, okB := solve(stretches)
	if !okA && !okB {
		return nil, nil
	}
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // deterministic non-cryptographic bootstrap resampling seed
	var as, bs []float64
	drawn := make([]stretch, len(stretches))
	for range resamples {
		for i := range drawn {
			drawn[i] = stretches[random.IntN(len(stretches))]
		}
		ra, rb, oka, okb := solve(drawn)
		if oka {
			as = append(as, ra)
		}
		if okb {
			bs = append(bs, rb)
		}
	}
	return rangeOf(a, okA, as), rangeOf(b, okB, bs)
}

func rangeOf(mid float64, ok bool, draws []float64) *Rate {
	if !ok || len(draws) < resamples/2 {
		return nil
	}
	return &Rate{Low: percentile(draws, 0.1), Mid: mid, High: percentile(draws, 0.9)}
}

// solve reports each rate only when the stretches can tell it apart from the other.
func solve(stretches []stretch) (a, b float64, okA, okB bool) {
	var pp, qq, pq, dp, dq float64
	for _, s := range stretches {
		pp, qq, pq = pp+s.playing*s.playing, qq+s.awake*s.awake, pq+s.playing*s.awake
		dp, dq = dp+s.drop*s.playing, dq+s.drop*s.awake
	}
	det := pp*qq - pq*pq
	switch {
	case pp > 0 && qq > 0 && det > 1e-9*pp*qq:
		a, b = (dp*qq-dq*pq)/det, (dq*pp-dp*pq)/det
		return math.Max(a, 0), math.Max(b, 0), true, true
	case pp > 0 && qq == 0:
		return math.Max(dp/pp, 0), 0, true, false
	case qq > 0 && pp == 0:
		return 0, math.Max(dq/qq, 0), false, true
	}
	return 0, 0, false, false
}

func percentile(values []float64, p float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	return sorted[int(math.Round(p*float64(len(sorted)-1)))]
}
