package zone

import (
	"testing"
	"time"
)

func TestQuietWindowEdges(t *testing.T) {
	for _, tc := range []struct {
		hour, start, end int
		want             bool
	}{{8, 8, 18, true}, {17, 8, 18, true}, {18, 8, 18, false}, {22, 22, 7, true}, {0, 22, 7, true}, {7, 22, 7, false}, {12, 12, 12, false}} {
		if got := QuietHour(tc.hour, tc.start, tc.end); got != tc.want {
			t.Error(tc, got)
		}
	}
}

func TestQuietHourTracksCurrentHouseholdZone(t *testing.T) {
	instant := time.Date(2026, 11, 22, 1, 0, 0, 0, time.UTC)
	household, err := New(t.Context(), memory{}, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	quietNow := func() bool { return QuietHour(instant.In(household.Location()).Hour(), 22, 7) }
	if !quietNow() {
		t.Fatal("01:00 should be quiet")
	}
	if _, err := household.Set(t.Context(), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	if quietNow() {
		t.Fatal("20:00 in the new household zone should be outside the window")
	}
}
