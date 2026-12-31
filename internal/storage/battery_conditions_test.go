package storage

import (
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/battery"
)

// The conditions at a reading are stored and read back; unknown stays unknown.
func TestBatteryConditionsRoundTrip(t *testing.T) {
	t.Parallel()
	s := batteryStore(t)
	at := time.Unix(1800000000, 0).UnixMilli()
	known := batteryRow(at)
	known.Conditions = battery.BatteryConditions{DayMode: batteryValue(false), Streaming: batteryValue(true), SleepTimer: batteryValue(false),
		Headphones: batteryValue(false), Bluetooth: batteryValue(true), Nightlight: batteryValue(true), DayBright: batteryValue(int64(100)),
		NightBright: batteryValue(int64(40)), DimTimeout: batteryValue(int64(60)), Shutdown: batteryValue(int64(3600)), ConditionsAt: at - 1000}
	unknown := batteryRow(at + 60000)
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{known, unknown}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	report, err := reportReader(s).BatteryReport(t.Context(), batteryFilter(at+60000))
	if err != nil || len(report.Samples) != 2 {
		t.Fatal(report, err)
	}
	if !reflect.DeepEqual(report.Samples[0].Conditions, known.Conditions) || !reflect.DeepEqual(report.Samples[1].Conditions, battery.BatteryConditions{}) {
		t.Fatalf("conditions %+v / %+v", report.Samples[0].Conditions, report.Samples[1].Conditions)
	}
	// A condition newer than its reading is refused by the schema.
	bad := batteryRow(at + 120000)
	bad.Conditions.ConditionsAt = at + 130000
	if err := s.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{bad}, Cutoff: 1, ContextCutoff: 1}); err == nil {
		t.Fatal("future conditions saved")
	}
}
