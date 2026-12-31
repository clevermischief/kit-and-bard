package routines

import (
	"errors"
	"reflect"
	"testing"
)

func testRefs() Refs {
	return Refs{
		Card:    func(id string) bool { return id == "card1" || id == "card2" },
		Player:  func(id string) bool { return id == "p1" || id == "p2" },
		Routine: func(id int64) bool { return id == 7 || id == 9 },
		Self:    9,
	}
}

func TestValidateNormalises(t *testing.T) {
	def := Definition{
		Name: "  Bedtime ", Enabled: true, Times: []string{"19:30", "07:05", "19:30"}, Players: []string{"p2", "p1", "p2"},
		Steps: []Step{
			{Type: StepVolume, Level: 6, CardID: "dropped"},
			{Type: StepLight, Colour: "#FF8C00"},
			{Type: StepPlay, CardID: "card1", ChapterKey: "01", TrackKey: "01", Wait: true},
			{Type: StepNext, CardID: "card2", ChapterKey: "dropped"},
			{Type: StepPauses, Pauses: 3, Seconds: 600},
			{Type: StepRoutine, RoutineID: 7},
		},
	}
	got, err := Validate(def, testRefs())
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Bedtime" || got.Days != "1111111" || !reflect.DeepEqual(got.Times, []string{"07:05", "19:30"}) {
		t.Fatalf("fields not normalised: %+v", got)
	}
	if !reflect.DeepEqual(got.Players, []string{"p2", "p1"}) {
		t.Fatalf("players %v", got.Players)
	}
	want := []Step{
		{Type: StepVolume, Level: 6},
		{Type: StepLight, Colour: "#ff8c00"},
		{Type: StepPlay, CardID: "card1", ChapterKey: "01", TrackKey: "01", Scope: ScopeChapter, Wait: true},
		{Type: StepNext, CardID: "card2"},
		{Type: StepPauses, Pauses: 3, Seconds: 600},
		{Type: StepRoutine, RoutineID: 7},
	}
	if !reflect.DeepEqual(got.Steps, want) {
		t.Fatalf("steps\n got %+v\nwant %+v", got.Steps, want)
	}
}

func TestValidateRejects(t *testing.T) {
	base := func() Definition {
		return Definition{Name: "x", Steps: []Step{{Type: StepStop}}}
	}
	cases := []struct {
		name  string
		edit  func(*Definition)
		step  int
		field string
	}{
		{"empty name", func(d *Definition) { d.Name = "   " }, 0, "name"},
		{"long name", func(d *Definition) { d.Name = string(make([]rune, 61)) }, 0, "name"},
		{"days", func(d *Definition) { d.Days = "11111" }, 0, "days"},
		{"days digits", func(d *Definition) { d.Days = "1111112" }, 0, "days"},
		{"time", func(d *Definition) { d.Times = []string{"24:00"} }, 0, "times"},
		{"time form", func(d *Definition) { d.Times = []string{"7:30"} }, 0, "times"},
		{"too many times", func(d *Definition) {
			d.Times = []string{"01:00", "02:00", "03:00", "04:00", "05:00", "06:00", "07:00", "08:00", "09:00"}
		}, 0, "times"},
		{"player", func(d *Definition) { d.Players = []string{"p3"} }, 0, "players"},
		{"no steps", func(d *Definition) { d.Steps = nil }, 0, "steps"},
		{"type", func(d *Definition) { d.Steps = []Step{{Type: "dance"}} }, 1, "type"},
		{"volume", func(d *Definition) { d.Steps = []Step{{Type: StepVolume, Level: 17}} }, 1, "level"},
		{"ramp length", func(d *Definition) { d.Steps = []Step{{Type: StepRamp, Level: 3, Seconds: 10}} }, 1, "seconds"},
		{"colour", func(d *Definition) { d.Steps = []Step{{Type: StepLight, Colour: "#12345g"}} }, 1, "colour"},
		{"card", func(d *Definition) { d.Steps = []Step{{Type: StepPlay, CardID: "other"}} }, 1, "card"},
		{"chapter without track", func(d *Definition) {
			d.Steps = []Step{{Type: StepPlay, CardID: "card1", ChapterKey: "01"}}
		}, 1, "track"},
		{"scope without keys", func(d *Definition) {
			d.Steps = []Step{{Type: StepPlay, CardID: "card1", Scope: ScopeTrack}}
		}, 1, "scope"},
		{"wait", func(d *Definition) { d.Steps = []Step{{Type: StepStop}, {Type: StepWait, Seconds: 5}} }, 2, "seconds"},
		{"sleep", func(d *Definition) { d.Steps = []Step{{Type: StepSleep, Seconds: 43201}} }, 1, "seconds"},
		{"pauses", func(d *Definition) { d.Steps = []Step{{Type: StepPauses, Pauses: 0, Seconds: 60}} }, 1, "pauses"},
		{"press time", func(d *Definition) { d.Steps = []Step{{Type: StepPauses, Pauses: 1, Seconds: 10}} }, 1, "seconds"},
		{"self", func(d *Definition) { d.Steps = []Step{{Type: StepRoutine, RoutineID: 9}} }, 1, "routine"},
		{"missing routine", func(d *Definition) { d.Steps = []Step{{Type: StepRoutine, RoutineID: 8}} }, 1, "routine"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			def := base()
			tc.edit(&def)
			_, err := Validate(def, testRefs())
			var verr *ValidationError
			if !errors.As(err, &verr) || !errors.Is(err, ErrInvalid) || verr.Field != tc.field || verr.Step != tc.step {
				t.Fatalf("got %v (%+v), want step %d field %s", err, verr, tc.step, tc.field)
			}
		})
	}
}

func TestValidateNilRefsAcceptNothing(t *testing.T) {
	_, err := Validate(Definition{Name: "x", Players: []string{"p1"}, Steps: []Step{{Type: StepStop}}}, Refs{})
	if !errors.Is(err, ErrInvalid) {
		t.Fatal("nil player check accepted a player")
	}
}

func FuzzValidate(f *testing.F) {
	f.Add("Bedtime", "1111100", "19:30", "volume", 8, "#ff0000", 60)
	f.Fuzz(func(t *testing.T, name, days, at, kind string, level int, colour string, seconds int) {
		def := Definition{Name: name, Days: days, Times: []string{at}, Steps: []Step{{Type: kind, Level: level, Colour: colour, Seconds: seconds, CardID: "card1"}}}
		got, err := Validate(def, testRefs())
		if err != nil {
			return
		}
		// A valid definition stays the same when validated again.
		again, err := Validate(got, testRefs())
		if err != nil || !reflect.DeepEqual(got, again) {
			t.Fatalf("not stable: %+v -> %+v (%v)", got, again, err)
		}
	})
}
