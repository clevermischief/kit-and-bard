package battery

import (
	"strconv"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

type observationState struct {
	seenBattery, seenCharging, savedAt int64
	generation                         uint64
	broken                             bool
	saved                              BatterySample
}

// observe accepts only genuinely new battery/charging receipts. Unchanged values
// are sampled at most once per minute; changed values at most once per ten seconds.
// Volume-only or playback-only reports cannot create a battery observation.
func observe(previous observationState, v actor.Snapshot, epoch string, now int64) (observationState, *BatterySample) {
	if v.Connection != "online" {
		previous.broken = true
		return previous, nil
	}
	if v.Battery == nil && previous.saved.Battery != nil {
		previous.broken = true
	}
	batAt, chargeAt := v.BatteryObservedAt, v.ChargingObservedAt
	if !recent(batAt, now) {
		batAt = 0
	}
	if !recent(chargeAt, now) {
		chargeAt = 0
	}
	if batAt <= previous.seenBattery && chargeAt <= previous.seenCharging {
		return previous, nil
	}
	previous.seenBattery, previous.seenCharging = max(previous.seenBattery, batAt), max(previous.seenCharging, chargeAt)
	at := max(batAt, chargeAt)
	if at <= previous.savedAt {
		return previous, nil
	}
	gap := previous.broken || previous.savedAt == 0 || at-previous.savedAt >= actor.FreshFor.Milliseconds()
	if !gap && at-previous.savedAt < 10000 {
		return previous, nil
	}
	sample := telemetry(v, batAt, chargeAt, now)
	if unchangedSoon(previous, sample, gap) {
		return previous, nil
	}
	if gap {
		previous.generation++
	}
	sample.SessionID = epoch + "-" + strconv.FormatUint(previous.generation, 10)
	previous.savedAt, previous.saved, previous.broken = at, sample, false
	return previous, &sample
}

func unchangedSoon(previous observationState, sample BatterySample, gap bool) bool {
	return !gap && sample.At-previous.savedAt < time.Minute.Milliseconds() && equal(previous.saved.Battery, sample.Battery) && equal(previous.saved.Charging, sample.Charging)
}

func telemetry(v actor.Snapshot, batAt, chargeAt, now int64) BatterySample {
	sample := BatterySample{PlayerID: v.Player.ID, At: max(batAt, chargeAt), BatteryAt: batAt, ChargingAt: chargeAt, VolumeAt: v.VolumeObservedAt}
	if batAt > 0 {
		sample.Battery = clone(v.Battery)
	}
	if chargeAt > 0 {
		sample.Charging = clone(v.Charging)
	}
	sample.Conditions = conditions(v, sample.At, now)
	if recent(sample.VolumeAt, now) && sample.VolumeAt <= sample.At {
		sample.Volume = clone(v.Volume)
	} else {
		sample.VolumeAt = 0
	}
	return sample
}

func recent(at, now int64) bool { return at > 0 && at <= now && now-at < actor.FreshFor.Milliseconds() }
func clone[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}
func equal[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func attachContext(sample *BatterySample, v actor.Snapshot, now int64) {
	if v.Playback != "playing" && v.Playback != "paused" && v.Playback != "stopped" {
		return
	}
	if !recent(v.PlaybackObservedAt, now) || !recent(v.CardObservedAt, now) || !yoto.ValidCardID(v.CardID) || (v.CardPresence != "physical" && v.CardPresence != "remote") {
		return
	}
	if v.PlaybackObservedAt > sample.At || v.CardObservedAt > sample.At {
		return
	}
	sample.CardID, sample.Playback = v.CardID, v.Playback
	sample.CardAt, sample.PlaybackAt = v.CardObservedAt, v.PlaybackObservedAt
}
