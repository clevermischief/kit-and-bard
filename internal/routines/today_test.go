package routines

import (
	"testing"
	"time"
)

func TestTodayListsStartTimesWithTheirRuns(t *testing.T) {
	loc := zone(t, "Europe/Berlin")
	now := time.Date(2026, 10, 30, 19, 40, 0, 0, loc) // Friday
	bed := Routine{ID: 2, Definition: Definition{Name: "Bed", Enabled: true, Days: allDays, Times: []string{"07:00", "19:30", "20:15"}, Players: []string{"p1"}}}
	other := Routine{ID: 1, Definition: Definition{Name: "Other", Enabled: true, Days: allDays, Times: []string{"19:30"}, Players: []string{"p2"}}}
	off := Routine{ID: 3, Definition: Definition{Name: "Off", Enabled: false, Days: allDays, Times: []string{"18:00"}, Players: []string{"p1"}}}
	weekend := Routine{ID: 4, Definition: Definition{Name: "Weekend", Enabled: true, Days: "0000011", Times: []string{"18:00"}, Players: []string{"p1"}}}
	runs := []Record{{ID: 9, Run: Run{RoutineID: 2, PlayerID: "p1", Slot: "2026-10-30 19:30", Status: StatusRunning}}}
	got := Today([]Routine{bed, other, off, weekend}, "p1", runs, now, loc)
	want := []struct {
		slot, status string
		run          int64
	}{{"2026-10-30 07:00", PlanMissed, 0}, {"2026-10-30 19:30", "running", 9}, {"2026-10-30 20:15", PlanUpcoming, 0}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Slot.Key != w.slot || got[i].Status != w.status || got[i].RunID != w.run || got[i].Name != "Bed" {
			t.Fatalf("item %d: %+v", i, got[i])
		}
	}
	if due := Today([]Routine{bed}, "p1", nil, now, loc); due[1].Status != PlanDue {
		t.Fatalf("unclaimed 19:30 at 19:40: %+v", due[1])
	}
}
