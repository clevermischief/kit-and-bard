package battery

import (
	"testing"

	"kitandbard/internal/actor"
)

func TestConditionsCopyOnlyWhatWasKnownAtTheReading(t *testing.T) {
	on, off, bright := true, false, int64(40)
	v := actor.Snapshot{DayMode: &off, Streaming: &on, Power: &actor.Power{Nightlight: &on, NightBright: &bright}, PowerObservedAt: 900_000}
	c := conditions(v, 1_000_000, 1_000_000)
	if c.DayMode == nil || *c.DayMode || c.Streaming == nil || !*c.Streaming || c.Nightlight == nil || !*c.Nightlight || *c.NightBright != 40 || c.ConditionsAt != 900_000 {
		t.Fatalf("conditions %+v", c)
	}
	// A status reply after the reading, or too old to trust, is not copied.
	if c := conditions(v, 800_000, 1_000_000); c.Nightlight != nil || c.ConditionsAt != 0 {
		t.Fatalf("newer status copied: %+v", c)
	}
	if c := conditions(v, 1_000_000, 900_000+actor.FreshFor.Milliseconds()); c.Nightlight != nil {
		t.Fatalf("stale status copied: %+v", c)
	}
	// The copy is independent of the snapshot.
	*v.Power.Nightlight = false
	if !*c.Nightlight {
		t.Fatal("conditions share memory with the snapshot")
	}
}
