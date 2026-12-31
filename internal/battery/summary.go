package battery

import "kitandbard/internal/actor"

// Summarize marks breaks instead of interpolating missing percentages. Paired
// observation time describes adjacent receipts, not proved continuous runtime.
func Summarize(samples []BatterySample, from, to int64) BatterySummary {
	summary := BatterySummary{Samples: len(samples)}
	var previous BatterySample
	for i := range samples {
		s := &samples[i]
		gap := previous.SessionID != "" && (previous.SessionID != s.SessionID || s.At-previous.At >= actor.FreshFor.Milliseconds())
		s.GapBefore = gap
		if gap {
			summary.Gaps++
		}
		if inRange(s.BatteryAt, from, to) && (s.BatteryAt != previous.BatteryAt || s.SessionID != previous.SessionID) {
			summary.BatteryReadings++
		}
		if inRange(s.ChargingAt, from, to) && (s.ChargingAt != previous.ChargingAt || s.SessionID != previous.SessionID) {
			summary.ChargingReadings++
		}
		if !gap {
			summary.PairedObservationMS += pairedTime(previous, *s, from, to)
		}
		previous = *s
	}
	summary.UncoveredMS = max(int64(0), to-from-summary.PairedObservationMS)
	return summary
}

func inRange(at, from, to int64) bool { return at > 0 && at >= from && at < to }

func pairedTime(previous, next BatterySample, from, to int64) int64 {
	if previous.Battery == nil || next.Battery == nil || next.BatteryAt <= previous.BatteryAt || next.BatteryAt-previous.BatteryAt >= actor.FreshFor.Milliseconds() {
		return 0
	}
	return max(int64(0), min(next.BatteryAt, to)-max(previous.BatteryAt, from))
}
