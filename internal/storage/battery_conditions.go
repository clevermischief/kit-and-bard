package storage

import (
	"kitandbard/internal/battery"
	"kitandbard/internal/storage/playersdb"
)

// Battery reading conditions to and from their nullable columns.

func withConditions(p playersdb.SaveBatterySampleParams, c battery.BatteryConditions) playersdb.SaveBatterySampleParams {
	p.DayMode, p.Streaming, p.SleepTimer = nullableBool(c.DayMode), nullableBool(c.Streaming), nullableBool(c.SleepTimer)
	p.Headphones, p.Bluetooth, p.Nightlight = nullableBool(c.Headphones), nullableBool(c.Bluetooth), nullableBool(c.Nightlight)
	p.DayBright, p.NightBright = nullableInt(c.DayBright), nullableInt(c.NightBright)
	p.DimTimeout, p.ShutdownTimeout, p.ConditionsAt = nullableInt(c.DimTimeout), nullableInt(c.Shutdown), c.ConditionsAt
	return p
}

func rowConditions(row playersdb.BatteryReportRowsRow) battery.BatteryConditions {
	return battery.BatteryConditions{DayMode: optionalBool(row.DayMode), Streaming: optionalBool(row.Streaming), SleepTimer: optionalBool(row.SleepTimer),
		Headphones: optionalBool(row.Headphones), Bluetooth: optionalBool(row.Bluetooth), Nightlight: optionalBool(row.Nightlight),
		DayBright: optionalInt(row.DayBright), NightBright: optionalInt(row.NightBright), DimTimeout: optionalInt(row.DimTimeout),
		Shutdown: optionalInt(row.ShutdownTimeout), ConditionsAt: row.ConditionsAt}
}
