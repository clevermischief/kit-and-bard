package battery

import (
	"math"
	"testing"
	"time"
)

func charge(at time.Time, level int64, charging bool) BatterySample {
	ms := at.UnixMilli()
	return BatterySample{PlayerID: "p", SessionID: "s", At: ms, Battery: &level, Charging: &charging, BatteryAt: ms, ChargingAt: ms}
}

// A charger half as fast as the assumed one, charging 30 points an hour from 30 to 90%.
func slowCharges(start time.Time, n int) []BatterySample {
	var out []BatterySample
	for c := range n {
		day := start.Add(time.Duration(c) * 24 * time.Hour)
		for i := range 25 {
			level := int64(30 + float64(i)*5*30/60) // a reading every 5 minutes
			out = append(out, charge(day.Add(time.Duration(i)*5*time.Minute), level, true))
		}
	}
	return out
}

func TestFitStartsFromTheAssumedRatesAndLearnsTheCharger(t *testing.T) {
	assumed := Fit(nil)
	if r, _ := assumed.Rate(State{Charging: true}, 45); math.Abs(r-(70-1.5)) > 1e-9 {
		t.Fatalf("assumed charge rate %v", r)
	}
	at := time.Unix(1800000000, 0)
	learned := Fit(Windows(slowCharges(at, 4), nil))
	r, _ := learned.Rate(State{Charging: true}, 45)
	if math.Abs(r-30) > 5 || learned.ChargeHours < LearnedChargeHours {
		t.Fatalf("learned %v from %v hours", r, learned.ChargeHours)
	}
}

func TestPredictChargesToFullWithTicksAndARange(t *testing.T) {
	m := Fit(nil)
	now := time.Unix(1800000000, 0).UnixMilli()
	f := Predict(m, State{Charging: true}, Now{At: now, Level: 20, Target: 97})
	if f.Kind != "charging" || f.Learned || f.Ends.At <= now || f.Mid[len(f.Mid)-1].Level != 97 {
		t.Fatalf("forecast %+v", f.Ends)
	}
	if len(f.Ticks) != 3 || f.Ticks[0].Level != 25 || f.Ticks[2].Level != 75 || f.Ticks[0].At >= f.Ticks[1].At || f.Ticks[1].At >= f.Ticks[2].At {
		t.Fatalf("ticks %+v", f.Ticks)
	}
	if f.Ends.Earliest >= f.Ends.At || f.Ends.At >= f.Ends.Latest {
		t.Fatalf("range %+v", f.Ends)
	}
	// A charge running at half the expected speed over the same levels moves "full" later.
	slow := Predict(m, State{Charging: true}, Now{At: now, Level: 50, Target: 97, Live: &Live{Rate: 30, Minutes: 40, From: 30, To: 50}})
	usual := Predict(m, State{Charging: true}, Now{At: now, Level: 50, Target: 97})
	if slow.Ends.At <= usual.Ends.At || slow.Live <= 0.5 {
		t.Fatalf("live did not slow it: %v vs %v", slow.Ends.At, usual.Ends.At)
	}
}

func TestPredictPlayingRunsDownAndLouderIsSooner(t *testing.T) {
	m := Fit(nil)
	now := time.Unix(1800000000, 0).UnixMilli()
	quiet := Predict(m, State{Playing: true, Volume: 0.2}, Now{At: now, Level: 80, Target: 0})
	loud := Predict(m, State{Playing: true, Volume: 0.9, Light: true}, Now{At: now, Level: 80, Target: 0})
	if quiet.Kind != "playing" || loud.Ends.At >= quiet.Ends.At || quiet.Mid[len(quiet.Mid)-1].Level != 0 {
		t.Fatalf("quiet %v loud %v", quiet.Ends.At, loud.Ends.At)
	}
	if len(quiet.Ticks) != 3 || quiet.Ticks[0].Level != 75 {
		t.Fatalf("ticks %+v", quiet.Ticks)
	}
}

func TestFullLevelIsTheUsualPeakNotATopUpBlip(t *testing.T) {
	at := time.Unix(1800000000, 0)
	samples := []BatterySample{charge(at, 90, true), charge(at.Add(5*time.Minute), 97, true), charge(at.Add(10*time.Minute), 97, false),
		charge(at.Add(2*time.Hour), 96, true), charge(at.Add(2*time.Hour+5*time.Minute), 97, true), charge(at.Add(2*time.Hour+10*time.Minute), 97, false),
		charge(at.Add(5*time.Hour), 99, true), charge(at.Add(5*time.Hour+5*time.Minute), 100, true)}
	if got := FullLevel(samples); got != 97 {
		t.Fatalf("full %v", got)
	}
	if FullLevel(nil) != 100 {
		t.Fatal("no charges should mean 100")
	}
}

func TestLookForecastsOnlyFromAFreshChargeOrPlay(t *testing.T) {
	at := time.Unix(1800000000, 0)
	log := []BatterySample{charge(at, 40, false), charge(at.Add(5*time.Minute), 39, false)}
	now := at.Add(6 * time.Minute).UnixMilli()
	if o := Look(Situation{Samples: log, Now: now}); o.State != "idle" || o.Forecast != nil {
		t.Fatalf("idle %+v", o)
	}
	if o := Look(Situation{Samples: log, Playing: true, Now: now}); o.State != "playing" || o.Forecast == nil || o.Forecast.Target != 0 || o.Record.Tolerance != LevelTolerance {
		t.Fatalf("playing %+v", o)
	}
	if o := Look(Situation{Samples: log, Playing: true, Now: at.Add(time.Hour).UnixMilli()}); o.State != "stale" {
		t.Fatalf("stale %+v", o)
	}
	if o := Look(Situation{Now: now}); o.State != "none" || o.Record.Checks == nil {
		t.Fatalf("none %+v", o)
	}
	full := append(log, charge(at.Add(10*time.Minute), 100, true))
	if o := Look(Situation{Samples: full, Now: now}); o.State != "full" {
		t.Fatalf("full %+v", o)
	}
}

// Four slow charges replayed: each is checked at 10 and 30 minutes in, and the record keeps
// the last five. Once the model has learned the slow charger, they are close enough.
func TestRecordReplaysPastChargesAndValidates(t *testing.T) {
	checks := ChargeChecks(slowCharges(time.Unix(1800000000, 0), 4), nil)
	if len(checks) != 8 {
		t.Fatalf("%d checks", len(checks))
	}
	r := Track(checks, ChargeTolerance)
	if len(r.Checks) != RecordSize || r.Checks[RecordSize-1].At != checks[7].At {
		t.Fatalf("record %+v", r)
	}
	if !r.Validated {
		t.Fatalf("not validated: %+v", r.Checks)
	}
	r.Checks[0].Off = ChargeTolerance + 1
	if Track(r.Checks, ChargeTolerance).Validated {
		t.Fatal("a miss should not validate")
	}
}
