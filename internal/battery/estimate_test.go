package battery

import (
	"math"
	"testing"
	"time"
)

// player simulates an invented player: it drains playRate points an hour while playing,
// awakeRate while awake and idle and asleepRate while off, and reports whole percents every
// five minutes while awake, as the status replies do.
type player struct {
	t                               *testing.T
	at                              time.Time
	level                           float64
	playRate, awakeRate, asleepRate float64
	samples                         []BatterySample
	plays                           []Listening
}

func (p *player) report(charging bool) {
	level, plugged := int64(math.Floor(p.level)), charging
	ms := p.at.UnixMilli()
	p.samples = append(p.samples, BatterySample{PlayerID: "invented", SessionID: "s", At: ms, BatteryAt: ms, ChargingAt: ms, Battery: &level, Charging: &plugged})
}

func (p *player) awake(d time.Duration, playing bool) {
	start := p.at
	rate := p.awakeRate
	if playing {
		rate = p.playRate
	}
	for elapsed := time.Duration(0); elapsed < d; elapsed += 5 * time.Minute {
		p.at = p.at.Add(5 * time.Minute)
		p.level -= rate * 5 / 60
		p.report(false)
	}
	if playing {
		p.plays = append(p.plays, Listening{Start: start.UnixMilli(), End: p.at.UnixMilli()})
	}
}

func (p *player) asleep(d time.Duration) {
	p.at = p.at.Add(d)
	p.level -= p.asleepRate * d.Hours()
	p.report(false)
}

func (p *player) charge() {
	p.at = p.at.Add(3 * time.Hour)
	p.level = 100
	p.report(true)
	p.at = p.at.Add(5 * time.Minute)
	p.report(false)
}

func invented(t *testing.T) *player {
	p := &player{t: t, at: time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC), level: 100, playRate: 6, awakeRate: 1.5, asleepRate: 0.25}
	p.report(false)
	return p
}

// typicalDay is a morning listen, an idle spell, bedtime listening and a night asleep.
func (p *player) typicalDay(morning, evening time.Duration) {
	p.awake(morning, true)
	p.awake(30*time.Minute, false)
	p.asleep(9 * time.Hour)
	p.awake(evening, true)
	p.awake(20*time.Minute, false)
	p.asleep(13 * time.Hour)
}

func TestEstimateFindsThePlayersOwnRates(t *testing.T) {
	p := invented(t)
	for day := range 6 {
		p.typicalDay(time.Duration(30+10*day)*time.Minute, time.Duration(45+5*day)*time.Minute)
		if p.level < 30 {
			p.charge()
		}
	}
	e := EstimateDischarge(p.samples, p.plays)
	if !e.Confident || e.Playing == nil || e.Awake == nil || e.Asleep == nil {
		t.Fatalf("not confident: %+v", e)
	}
	within(t, "playing", *e.Playing, 6)
	// Under an hour of idle time a day pins the idle rate down only loosely: its range must
	// still hold the truth.
	if e.Awake.Low > 1.5 || e.Awake.High < 1.5 {
		t.Fatalf("awake range %+v misses 1.5", *e.Awake)
	}
	if e.Asleep.Mid < 0.15 || e.Asleep.Mid > 0.35 {
		t.Fatalf("asleep %+v", *e.Asleep)
	}
	shortest, longest := ListeningLeft(60, *e.Playing)
	if shortest > 10 || longest < 10 || shortest <= 0 {
		t.Fatalf("60%% at 6 points an hour is 10 hours; range %.1f-%.1f", shortest, longest)
	}
}

func within(t *testing.T, name string, r Rate, truth float64) {
	t.Helper()
	if math.Abs(r.Mid-truth)/truth > 0.2 || r.Low > r.Mid || r.Mid > r.High {
		t.Fatalf("%s rate %+v, truth %.1f", name, r, truth)
	}
}

func TestTooLittleListeningIsNotConfident(t *testing.T) {
	p := invented(t)
	p.typicalDay(40*time.Minute, 50*time.Minute)
	e := EstimateDischarge(p.samples, p.plays)
	if e.Confident || e.PlayingHours > 2 {
		t.Fatalf("one day of evidence was confident: %+v", e)
	}
}

func TestChargingAndRisesBreakStretches(t *testing.T) {
	p := invented(t)
	p.awake(time.Hour, true)
	p.at = p.at.Add(5 * time.Minute)
	p.report(true) // plugged in: the stretch ends
	p.at = p.at.Add(5 * time.Minute)
	p.level += 5 // unplugged after a short charge: a rise, not a drop
	p.report(false)
	p.awake(time.Hour, true)
	e := EstimateDischarge(p.samples, p.plays)
	if e.Runs != 2 || e.AsleepSpans != 0 {
		t.Fatalf("want two stretches and no asleep span: %+v", e)
	}
	if e.Playing == nil || math.Abs(e.Playing.Mid-6) > 1.5 {
		t.Fatalf("a charge leaked into the rate: %+v", e.Playing)
	}
}

func TestUnknownReadingsAndShortStretchesAreIgnored(t *testing.T) {
	level := int64(80)
	samples := []BatterySample{{BatteryAt: 1, Battery: &level}, {BatteryAt: 2, Charging: new(bool)}}
	if e := EstimateDischarge(samples, nil); e.Readings != 0 || e.Playing != nil || e.Confident {
		t.Fatalf("readings without both values were used: %+v", e)
	}
	p := invented(t)
	p.awake(15*time.Minute, true)
	if e := EstimateDischarge(p.samples, p.plays); e.Runs != 0 || e.Playing != nil {
		t.Fatalf("a 15-minute stretch was used: %+v", e)
	}
	if shortest, longest := ListeningLeft(50, Rate{}); shortest != 0 || longest != 0 {
		t.Fatal("hours from an unknown rate")
	}
}
