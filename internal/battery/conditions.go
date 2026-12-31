package battery

import "kitandbard/internal/actor"

// BatteryConditions are the things besides playback that use the battery, as known at a reading.
// Each is nil when the player did not report it or the report was stale. The
// playing card comes from History, not from here.
type BatteryConditions struct {
	DayMode     *bool  `json:"day_mode"`
	Streaming   *bool  `json:"streaming"`
	SleepTimer  *bool  `json:"sleep_timer"`
	Headphones  *bool  `json:"headphones"`
	Bluetooth   *bool  `json:"bluetooth"`
	Nightlight  *bool  `json:"nightlight"`
	DayBright   *int64 `json:"day_bright"`
	NightBright *int64 `json:"night_bright"`
	DimTimeout  *int64 `json:"dim_timeout"`
	Shutdown    *int64 `json:"shutdown_timeout"`
	// ConditionsAt is when the status reply the headphones, light and display came from arrived.
	ConditionsAt int64 `json:"conditions_at"`
}

// conditions copies what the snapshot knows at the reading's time; nothing newer than it.
func conditions(v actor.Snapshot, at, now int64) BatteryConditions {
	c := BatteryConditions{DayMode: clone(v.DayMode), Streaming: clone(v.Streaming), SleepTimer: clone(v.SleepTimerActive)}
	if p := v.Power; p != nil && recent(v.PowerObservedAt, now) && v.PowerObservedAt <= at {
		c.Headphones, c.Bluetooth, c.Nightlight = clone(p.Headphones), clone(p.Bluetooth), clone(p.Nightlight)
		c.DayBright, c.NightBright = clone(p.DayBright), clone(p.NightBright)
		c.DimTimeout, c.Shutdown = clone(p.DimTimeout), clone(p.Shutdown)
		c.ConditionsAt = v.PowerObservedAt
	}
	return c
}
