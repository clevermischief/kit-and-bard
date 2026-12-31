package actor

import "time"

// Power is what a status reply says about things that use the battery besides playback:
// headphones, the night light and the display settings. A field the player does
// not report (a mini has no night light) stays nil. Values are copied, never shared.
type Power struct {
	Headphones  *bool  // wired headphones in (status `headphones`)
	Bluetooth   *bool  // Bluetooth headphones connected (`bluetoothHp`)
	Nightlight  *bool  // night light on: `nightlightMode` other than "off"; the colour is not reported
	DayBright   *int64 // day display brightness setting (`dayBright`)
	NightBright *int64 // night display brightness setting (`nightBright`)
	DimTimeout  *int64 // seconds before the display dims (`dbatTimeout`)
	Shutdown    *int64 // seconds idle before the player turns itself off (`shutdownTimeout`)
}

// powerStatus holds the status fields Power is read from; absent fields stay nil.
type powerStatus struct {
	Headphones  *int    `json:"headphones"`
	Bluetooth   *int    `json:"bluetoothHp"`
	Nightlight  *string `json:"nightlightMode"`
	DayBright   *int    `json:"dayBright"`
	NightBright *int    `json:"nightBright"`
	DimTimeout  *int    `json:"dbatTimeout"`
	Shutdown    *int    `json:"shutdownTimeout"`
}

func (p powerStatus) present() bool {
	return p.Headphones != nil || p.Bluetooth != nil || p.Nightlight != nil || p.DayBright != nil || p.NightBright != nil || p.DimTimeout != nil || p.Shutdown != nil
}

func flag(value *int) *bool {
	if value == nil || (*value != 0 && *value != 1) {
		return nil
	}
	on := *value == 1
	return &on
}

func bounded(value *int, limit int) *int64 {
	if value == nil || *value < 0 || *value > limit {
		return nil
	}
	v := int64(*value)
	return &v
}

func (p powerStatus) power() Power {
	out := Power{Headphones: flag(p.Headphones), Bluetooth: flag(p.Bluetooth),
		DayBright: bounded(p.DayBright, 255), NightBright: bounded(p.NightBright, 255),
		DimTimeout: bounded(p.DimTimeout, 86400), Shutdown: bounded(p.Shutdown, 86400)}
	if p.Nightlight != nil && *p.Nightlight != "" {
		on := *p.Nightlight != "off"
		out.Nightlight = &on
	}
	return out
}

// applyPower replaces the whole reading: each status reply carries the player's full field set.
func applyPower(s State, p powerStatus, at time.Time) State {
	if p.present() {
		set(&s.power, p.power(), at)
	} else {
		s.power.value.Headphones, s.power.value.Bluetooth = nil, nil
	}
	return s
}

func projectPower(s State, now time.Time, v Snapshot) Snapshot {
	if !freshWithin(s.power, now, BatteryFreshFor) {
		return v
	}
	p := s.power.value
	v.Power = &Power{Headphones: clone(p.Headphones), Bluetooth: clone(p.Bluetooth), Nightlight: clone(p.Nightlight),
		DayBright: clone(p.DayBright), NightBright: clone(p.NightBright), DimTimeout: clone(p.DimTimeout), Shutdown: clone(p.Shutdown)}
	v.PowerObservedAt = s.power.at.UnixMilli()
	return v
}

func clone[T any](value *T) *T {
	if value == nil {
		return nil
	}
	c := *value
	return &c
}
