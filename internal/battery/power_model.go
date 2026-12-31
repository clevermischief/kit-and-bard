package battery

import (
	"math"
	"slices"
	"time"
)

// The power model: one player's battery change per hour as charging minus what is
// using power. It starts from assumed rates and moves towards what this player's own
// readings show, so a slow charger, or a card playing loudly while it charges, is learned
// rather than assumed. Pure; learned per player inside the household.

// Feature indexes. A window's feature is hours spent in that state, so a coefficient is
// points per hour. Charging adds; everything else uses power.
const (
	fChargeLow  = iota // charging below 30%: fast just after plugging in
	fCharge            // charging from 30 to 60%
	fChargeMid         // charging from 60 to 90%
	fChargeHigh        // charging at 90% or more, where it slows most
	fAwake             // awake: the base drain of a player that is on
	fPlaying           // playing a card
	fLoud              // playing, times volume (0 to 1): louder uses more
	fLight             // night light on
	fStream            // player-reported streaming flag
	fBluetooth         // Bluetooth headphones
	features
)

// prior is the assumed rate for each feature (points per hour) and how sure it is (the
// standard deviation of that assumption). Charging starts fast and slows as the battery fills.
func prior() (mean, spread [features]float64) {
	mean = [features]float64{fChargeLow: 100, fCharge: 70, fChargeMid: 50, fChargeHigh: 30, fAwake: -1.5, fPlaying: -6, fLoud: -6, fLight: -1, fStream: -1, fBluetooth: -0.5}
	spread = [features]float64{fChargeLow: 50, fCharge: 30, fChargeMid: 25, fChargeHigh: 20, fAwake: 2, fPlaying: 5, fLoud: 5, fLight: 2, fStream: 2, fBluetooth: 2}
	return mean, spread
}

const (
	// windowSpan: readings are whole percents, so a window must be long enough to move a few
	// points before it says anything about a rate.
	windowSpan = 15 * time.Minute
	// joinGap keeps one missed status reply (they come every five minutes) inside a window.
	joinGap = 16 * time.Minute
	// readingNoise is the spread of one window's change from rounding to whole percents.
	readingNoise = 1.0
)

// Window is a stretch of awake readings with one charging state: the change, and hours
// spent in each feature.
type Window struct {
	From, To int64
	Change   float64
	X        [features]float64
}

// Model is the fitted rates and their uncertainty.
type Model struct {
	Rates   [features]float64
	Cov     [features][features]float64
	Windows int
	// ChargeHours and PlayHours say how much of this player's own evidence is behind it.
	ChargeHours, PlayHours float64
	// Spread is how far one session's rate strays from the fitted rate (points per hour),
	// measured on the windows: evenings and chargers differ, beyond what the rates explain.
	Spread float64
}

// State is what the player is doing, for a forecast.
type State struct {
	Charging                    bool
	Playing                     bool
	Volume                      float64 // 0 to 1
	Light, Streaming, Bluetooth bool
}

// featuresAt is one hour in a state at a level.
func featuresAt(s State, level float64) [features]float64 {
	var x [features]float64
	x[fAwake] = 1
	if s.Charging {
		x[chargeBand(level)] = 1
	}
	if s.Playing {
		x[fPlaying], x[fLoud] = 1, s.Volume
	}
	x[fLight], x[fStream], x[fBluetooth] = flagHours(s.Light), flagHours(s.Streaming), flagHours(s.Bluetooth)
	return x
}

func chargeBand(level float64) int {
	switch {
	case level < 30:
		return fChargeLow
	case level < 60:
		return fCharge
	case level < 90:
		return fChargeMid
	}
	return fChargeHigh
}

func flagHours(on bool) float64 {
	if on {
		return 1
	}
	return 0
}

// Rate is the model's change in points per hour in a state at a level, and its spread.
func (m Model) Rate(s State, level float64) (mid, spread float64) {
	x := featuresAt(s, level)
	for i := range features {
		mid += m.Rates[i] * x[i]
	}
	var v float64
	for i := range features {
		for j := range features {
			v += x[i] * m.Cov[i][j] * x[j]
		}
	}
	return mid, math.Sqrt(max(v, 0) + m.Spread*m.Spread)
}

type point struct {
	at     int64
	level  float64
	charge bool
	volume float64 // 0 to 1, -1 unknown
	light  bool
	stream bool
	blue   bool
}

func points(samples []BatterySample) []point {
	out := make([]point, 0, len(samples))
	volume := -1.0
	for _, s := range samples {
		if s.Volume != nil {
			volume = float64(*s.Volume) / 100
		}
		if s.Battery == nil || s.Charging == nil || s.BatteryAt <= 0 {
			continue
		}
		c := s.Conditions
		out = append(out, point{at: s.BatteryAt, level: float64(*s.Battery), charge: *s.Charging, volume: volume,
			light: is(c.Nightlight), stream: is(c.Streaming), blue: is(c.Bluetooth)})
	}
	slices.SortFunc(out, func(a, b point) int { return int(a.at - b.at) })
	return slices.CompactFunc(out, func(a, b point) bool { return a.at == b.at })
}

func is(v *bool) bool { return v != nil && *v }

// Windows cuts the readings into windows of about windowSpan, never across a gap, a change
// of charging, or a jump of the kind a reconnect causes.
func Windows(samples []BatterySample, plays []Listening) []Window {
	ps := points(samples)
	var out []Window
	start := 0
	for i := 1; i <= len(ps); i++ {
		end := i == len(ps) || ps[i].at-ps[i-1].at > joinGap.Milliseconds() || ps[i].charge != ps[start].charge
		if !end && ps[i].at-ps[start].at < windowSpan.Milliseconds() {
			continue
		}
		last := i - 1
		if !end {
			last = i
		}
		// A charger topping up a full battery says nothing about how fast it charges.
		topUp := ps[start].charge && ps[start].level >= 95
		if last > start && !topUp && ps[last].at-ps[start].at >= (windowSpan/2).Milliseconds() {
			out = append(out, window(ps[start:last+1], plays))
		}
		start = last
		if end {
			start = i
		}
	}
	return out
}

func window(ps []point, plays []Listening) Window {
	first, last := ps[0], ps[len(ps)-1]
	w := Window{From: first.at, To: last.at, Change: last.level - first.level}
	for i := 1; i < len(ps); i++ {
		a, b := ps[i-1], ps[i]
		h := hours(b.at - a.at)
		played := overlap(a.at, b.at, plays)
		x := featuresAt(State{Charging: a.charge, Light: a.light, Streaming: a.stream, Bluetooth: a.blue}, (a.level+b.level)/2)
		for j := range features {
			w.X[j] += x[j] * h
		}
		w.X[fPlaying] += played
		if a.volume >= 0 {
			w.X[fLoud] += played * a.volume
		} else {
			w.X[fLoud] += played * 0.5
		}
	}
	return w
}

// Fit is Bayesian linear regression: the prior counts as evidence, and each window pulls
// the rates towards what was seen. With no windows it returns the prior.
func Fit(windows []Window) Model {
	mean, spread := prior()
	var a [features][features]float64
	var b [features]float64
	for i := range features {
		a[i][i] = 1 / (spread[i] * spread[i])
		b[i] = mean[i] * a[i][i]
	}
	m := Model{Windows: len(windows)}
	for _, w := range windows {
		for i := range features {
			for j := range features {
				a[i][j] += w.X[i] * w.X[j] / (readingNoise * readingNoise)
			}
			b[i] += w.X[i] * w.Change / (readingNoise * readingNoise)
		}
		m.ChargeHours += w.X[fChargeLow] + w.X[fCharge] + w.X[fChargeMid] + w.X[fChargeHigh]
		m.PlayHours += w.X[fPlaying]
	}
	m.Cov = invert(a)
	for i := range features {
		for j := range features {
			m.Rates[i] += m.Cov[i][j] * b[j]
		}
	}
	m.measureSpread(windows)
	return m
}

// measureSpread is the duration-weighted spread of each window's rate around the fit.
func (m *Model) measureSpread(windows []Window) {
	var sum, weight float64
	for _, w := range windows {
		var fit, h float64
		for i := range features {
			fit += m.Rates[i] * w.X[i]
		}
		h = hours(w.To - w.From)
		if h <= 0 {
			continue
		}
		miss := (w.Change - fit) / h
		sum, weight = sum+miss*miss*h, weight+h
	}
	m.Spread = 3 // assumed until there are windows to measure
	if weight >= 1 {
		m.Spread = math.Sqrt(sum / weight)
	}
}

// invert is Gauss-Jordan on a small, symmetric positive-definite matrix (the prior keeps it so).
func invert(a [features][features]float64) [features][features]float64 {
	var inv [features][features]float64
	for i := range features {
		inv[i][i] = 1
	}
	for col := range features {
		pivot := a[col][col]
		for j := range features {
			a[col][j] /= pivot
			inv[col][j] /= pivot
		}
		for row := range features {
			if row == col {
				continue
			}
			f := a[row][col]
			for j := range features {
				a[row][j] -= f * a[col][j]
				inv[row][j] -= f * inv[col][j]
			}
		}
	}
	return inv
}
