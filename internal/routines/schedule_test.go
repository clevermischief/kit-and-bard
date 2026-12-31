package routines

import (
	"testing"
	"time"
	_ "time/tzdata" // fixed zone data, so tests do not depend on the host
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func keys(slots []Slot) []string {
	out := make([]string, 0, len(slots))
	for _, s := range slots {
		out = append(out, s.Key)
	}
	return out
}

func TestDueWindowAndDays(t *testing.T) {
	loc := zone(t, "Europe/London")
	def := Definition{Enabled: true, Days: "1111100", Times: []string{"19:30", "20:00"}}
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		now  string
		want []string
	}{
		{"2026-10-30 19:29", nil},                          // Friday, before
		{"2026-10-30 19:30", []string{"2026-10-30 19:30"}}, // at the start
		{"2026-10-30 19:59", []string{"2026-10-30 19:30"}}, // still in its window
		{"2026-10-30 20:05", []string{"2026-10-30 20:00"}}, // 19:30 window over
		{"2026-10-30 20:30", nil},                          // both windows over
		{"2026-10-31 19:31", nil},                          // Saturday is off
	}
	for _, tc := range cases {
		got := keys(Due(def, at(tc.now), loc))
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v want %v", tc.now, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: got %v want %v", tc.now, got, tc.want)
			}
		}
	}
	def.Enabled = false
	if Due(def, at("2026-10-30 19:30"), loc) != nil {
		t.Fatal("disabled routine was due")
	}
}

func TestDueAcrossMidnightUsesStartDay(t *testing.T) {
	loc := zone(t, "Europe/London")
	def := Definition{Enabled: true, Days: "0000100", Times: []string{"23:50"}} // Fridays only
	now := time.Date(2026, 10, 31, 0, 10, 0, 0, loc)                            // Saturday 00:10
	got := keys(Due(def, now, loc))
	if len(got) != 1 || got[0] != "2026-10-30 23:50" {
		t.Fatalf("got %v", got)
	}
}

func TestDueDaylightSaving(t *testing.T) {
	loc := zone(t, "America/New_York")
	// In spring, 02:00 springs forward to 03:00: 02:30 does not exist that day.
	spring := Definition{Enabled: true, Days: allDays, Times: []string{"02:30"}}
	for minute := 0; minute < 180; minute += 5 {
		now := time.Date(2026, 3, 8, 1, 0, 0, 0, loc).Add(time.Duration(minute) * time.Minute)
		if got := Due(spring, now, loc); len(got) != 0 {
			t.Fatalf("skipped time ran at %v: %v", now, keys(got))
		}
	}
	// In fall, 01:30 happens twice: one key, so it is claimed once.
	autumn := Definition{Enabled: true, Days: allDays, Times: []string{"01:30"}}
	first := time.Date(2026, 11, 1, 5, 35, 0, 0, time.UTC)  // 01:35 EDT
	second := time.Date(2026, 11, 1, 6, 35, 0, 0, time.UTC) // 01:35 EST
	a, b := keys(Due(autumn, first, loc)), keys(Due(autumn, second, loc))
	if len(a)+len(b) == 0 {
		t.Fatal("repeated time never due")
	}
	for _, k := range append(a, b...) {
		if k != "2026-11-01 01:30" {
			t.Fatalf("unexpected key %s", k)
		}
	}
}

func TestArbitrate(t *testing.T) {
	at := time.Unix(1800000000, 0)
	c := func(id int64, offset time.Duration) Candidate {
		return Candidate{RoutineID: id, Slot: Slot{Key: "k", Start: at.Add(offset)}}
	}
	outcomes := func(ds []Decision) map[int64]string {
		out := map[int64]string{}
		for _, d := range ds {
			out[d.RoutineID] = d.Outcome + "/" + d.Reason
		}
		return out
	}
	got := outcomes(Arbitrate([]Candidate{c(5, 0), c(2, 0)}, nil))
	if got[2] != "start/" || got[5] != "superseded/same_minute" {
		t.Fatalf("same minute: %v", got)
	}
	got = outcomes(Arbitrate([]Candidate{c(2, 0)}, &Active{RoutineID: 3, Scheduled: true}))
	if got[2] != "start/" {
		t.Fatalf("scheduled replaces scheduled: %v", got)
	}
	got = outcomes(Arbitrate([]Candidate{c(2, 0)}, &Active{RoutineID: 3, Scheduled: false}))
	got2 := outcomes(Arbitrate([]Candidate{c(2, 0)}, &Active{RoutineID: 3, Scheduled: true}))
	if got[2] != "superseded/manual_run" || got2[2] != "start/" {
		t.Fatalf("manual run: %v %v", got, got2)
	}
	got = outcomes(Arbitrate([]Candidate{c(3, 0)}, &Active{RoutineID: 3}))
	if got[3] != "carry_on/" {
		t.Fatalf("same routine: %v", got)
	}
	got = outcomes(Arbitrate([]Candidate{c(4, 15*time.Minute), c(2, 0)}, nil))
	if got[2] != "superseded/newer_start" || got[4] != "start/" {
		t.Fatalf("newest wins: %v", got)
	}
}
