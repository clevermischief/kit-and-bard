package battery

import (
	"testing"
	"time"

	"kitandbard/internal/actor"
)

func ptr[T any](value T) *T { return &value }
func report(at int64) actor.Snapshot {
	return actor.Snapshot{Player: actor.Identity{ID: "p"}, Connection: "online", Battery: ptr(int64(50)), BatteryObservedAt: at,
		Charging: ptr(false), ChargingObservedAt: at, Volume: ptr(int64(25)), VolumeObservedAt: at,
		CardID: "CardA", CardPresence: "physical", CardObservedAt: at, Playback: "playing", PlaybackObservedAt: at}
}

func TestPassiveSamplesUseFieldReceiptsAndPreserveUnknownAndZero(t *testing.T) {
	at := int64(1800000000000)
	v := report(at)
	v.Battery = ptr(int64(0))
	v.Volume = nil
	v.VolumeObservedAt = 0
	state, sample := observe(observationState{}, v, "epoch", at)
	if sample == nil || sample.Battery == nil || *sample.Battery != 0 || sample.Charging == nil || *sample.Charging || sample.Volume != nil {
		t.Fatal(sample)
	}
	// Redraws, ACKs and volume-only receipts keep old battery/charging clocks.
	v.ObservedAt = at + 20000
	v.Volume = ptr(int64(100))
	v.VolumeObservedAt = at + 20000
	if _, next := observe(state, v, "epoch", at+20000); next != nil {
		t.Fatal("unrelated event created a sample")
	}
	v = report(at + 30000)
	v.Battery = nil
	v.BatteryObservedAt = 0
	state, sample = observe(state, v, "epoch", at+30000)
	if sample == nil || sample.Battery != nil || sample.BatteryAt != 0 || sample.Charging == nil {
		t.Fatal(sample)
	}
	v = report(at + 3*time.Minute.Milliseconds())
	_, sample = observe(state, v, "epoch", v.BatteryObservedAt)
	if sample == nil || sample.SessionID == state.saved.SessionID {
		t.Fatal("gap reused a segment")
	}
}

func TestBatterySamplingLimitsAndDisconnectSegments(t *testing.T) {
	at := int64(1800000000000)
	state, _ := observe(observationState{}, report(at), "epoch", at)
	if next, sample := observe(state, report(at+30000), "epoch", at+30000); sample != nil {
		t.Fatal(next, sample)
	}
	changed := report(at + 5000)
	changed.Battery = ptr(int64(49))
	if _, sample := observe(state, changed, "epoch", at+5000); sample != nil {
		t.Fatal("ten-second bound ignored")
	}
	changed.BatteryObservedAt = at + 15000
	changed.ChargingObservedAt = at + 15000
	changed.VolumeObservedAt = at + 15000
	state, sample := observe(state, changed, "epoch", at+15000)
	if sample == nil || *sample.Battery != 49 {
		t.Fatal(sample)
	}
	v := report(at + 20000)
	v.Connection = "offline"
	state, _ = observe(state, v, "epoch", at+20000)
	_, sample = observe(state, report(at+25000), "epoch", at+25000)
	if sample == nil || sample.SessionID == state.saved.SessionID {
		t.Fatal("short disconnect joined observations")
	}
}

func TestBatteryContextRequiresFreshContemporaneousEvidence(t *testing.T) {
	at := int64(1800000000000)
	v := report(at)
	for _, edit := range []func(*actor.Snapshot){
		func(v *actor.Snapshot) { v.PlaybackObservedAt = at - 150000 }, func(v *actor.Snapshot) { v.CardObservedAt = at + 1 },
		func(v *actor.Snapshot) { v.CardPresence = "alarm" }, func(v *actor.Snapshot) { v.Playback = "unknown" },
		func(v *actor.Snapshot) { v.CardPresence = "unknown" },
	} {
		bad := v
		edit(&bad)
		sample := BatterySample{At: at}
		attachContext(&sample, bad, at)
		if sample.CardID != "" {
			t.Fatal("unsupported context", sample)
		}
	}
	sample := BatterySample{At: at}
	attachContext(&sample, v, at)
	if sample.CardID != "CardA" || sample.CardAt != at || sample.PlaybackAt != at {
		t.Fatal(sample)
	}
}

func TestBatterySummaryDoesNotFillGapsAndCountsIndependentClocks(t *testing.T) {
	at := int64(1800000000000)
	samples := []BatterySample{
		{SessionID: "one", At: at, Battery: ptr(int64(50)), BatteryAt: at, Charging: ptr(false), ChargingAt: at},
		{SessionID: "one", At: at + 60000, Battery: ptr(int64(49)), BatteryAt: at + 60000, Charging: ptr(false), ChargingAt: at},
		{SessionID: "two", At: at + 90000, Battery: ptr(int64(48)), BatteryAt: at + 90000},
		{SessionID: "two", At: at + 300000, Battery: ptr(int64(47)), BatteryAt: at + 300000},
	}
	s := Summarize(samples, at, at+360000)
	if s.Samples != 4 || s.BatteryReadings != 4 || s.ChargingReadings != 1 || s.PairedObservationMS != 60000 || s.UncoveredMS != 300000 || s.Gaps != 2 {
		t.Fatal(s)
	}
	if !samples[2].GapBefore || !samples[3].GapBefore {
		t.Fatal(samples)
	}
}

func TestUnknownBatteryBreaksReceiptContinuity(t *testing.T) {
	at := int64(1800000000000)
	state, _ := observe(observationState{}, report(at), "epoch", at)
	unknown := report(at)
	unknown.Battery = nil
	unknown.BatteryObservedAt = 0
	state, sample := observe(state, unknown, "epoch", at+20000)
	if sample != nil {
		t.Fatal("unknown report invented a sample")
	}
	_, sample = observe(state, report(at+60000), "epoch", at+60000)
	if sample == nil || sample.SessionID == state.saved.SessionID {
		t.Fatal("unknown interval joined endpoints")
	}
}
