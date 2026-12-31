package routines

import (
	"errors"
	"testing"
	"time"
)

// rampTo checks the next ramp command after one interval and reports it as heard.
func (d *driver) rampTo(interval time.Duration, level int) {
	d.t.Helper()
	d.advance(interval)
	c := d.tick()
	d.expect(c, "volume_set")
	if c.Level != level {
		d.t.Fatalf("level %d, want %d", c.Level, level)
	}
	d.ok()
	d.player.VolumeStep = ptr(level)
	d.observe()
}

func TestRampFromAStartLevelDown(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepRamp, From: ptr(6), Level: 3, Seconds: 300}}, false)
	c := d.observe() // first jump to the start level
	d.expect(c, "volume_set")
	if c.Level != 6 {
		t.Fatalf("start level %d", c.Level)
	}
	d.ok()
	d.player.VolumeStep = ptr(6)
	d.observe()
	for _, level := range []int{5, 4, 3} {
		d.rampTo(100*time.Second, level)
	}
	d.advance(100 * time.Second)
	d.tick()
	d.status(StatusDone, "")
	if d.run.ChildVolume {
		t.Fatal("ramp taken as the child's volume")
	}
}

func TestVolumeStaysWithinThePlayersMaximum(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepVolume, Level: 12}}, false)
	d.player.VolumeMax = ptr(7)
	c := d.observe()
	d.expect(c, "volume_set")
	if c.Level != 7 || d.run.Notes[0] != (Note{Code: "volume_limited", Value: "7", At: d.now.UnixMilli()}) {
		t.Fatalf("command %+v notes %+v", c, d.run.Notes)
	}

	// A ramp up to 12 under a maximum of 10 stops at 10.
	d = newDriver(t, []Step{{Type: StepRamp, Level: 12, Seconds: 120}}, false)
	d.player.VolumeMax = ptr(10)
	d.observe()
	if d.run.S.Phase != "ramp" || !NextWake(d.run).Equal(d.now.Add(time.Minute)) {
		t.Fatalf("ramp state %+v", d.run.S)
	}
	d.rampTo(time.Minute, 9)
	d.rampTo(time.Minute, 10)
	d.advance(time.Minute)
	d.tick()
	d.status(StatusDone, "")
}

func TestNightMaximumMidRampIsNotTheChild(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepRamp, From: ptr(4), Level: 12, Seconds: 480}, {Type: StepVolume, Level: 9}}, false)
	d.player.VolumeStep, d.player.VolumeMax = ptr(4), ptr(16)
	d.observe()
	d.rampTo(time.Minute, 5)
	d.rampTo(time.Minute, 6)
	// Night starts: the player lowers its own volume to the night maximum.
	d.advance(30 * time.Second)
	d.player.VolumeStep, d.player.VolumeMax = ptr(3), ptr(3)
	d.observe()
	if d.run.ChildVolume {
		t.Fatal("night maximum taken as the child's choice")
	}
	d.advance(30 * time.Second)
	c := d.tick() // ramp over at the new maximum; the next step is capped too
	d.expect(c, "volume_set")
	if c.Level != 3 || d.run.Step != 1 {
		t.Fatalf("command %+v step %d", c, d.run.Step)
	}
}

func TestNightMaximumBetweenStepsIsNotTheChild(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepWait, Seconds: 600}, {Type: StepVolume, Level: 5}}, false)
	d.player.VolumeMax = ptr(16)
	d.observe()
	d.advance(5 * time.Minute)
	d.player.VolumeStep, d.player.VolumeMax = ptr(4), ptr(4)
	d.observe()
	d.advance(5 * time.Minute)
	c := d.tick()
	d.expect(c, "volume_set")
	if c.Level != 4 || d.run.ChildVolume {
		t.Fatalf("command %+v child %v", c, d.run.ChildVolume)
	}
}

func TestRampStartLevelValidation(t *testing.T) {
	def := Definition{Name: "R", Steps: []Step{{Type: StepRamp, From: ptr(17), Level: 3, Seconds: 60}}}
	var verr *ValidationError
	if _, err := Validate(def, Refs{}); !errors.As(err, &verr) || verr.Field != "from" {
		t.Fatalf("from 17: %v", err)
	}
	def.Steps = []Step{{Type: StepVolume, From: ptr(2), Level: 3}, {Type: StepRamp, From: ptr(0), Level: 3, Seconds: 60}}
	got, err := Validate(def, Refs{})
	if err != nil || got.Steps[0].From != nil || got.Steps[1].From == nil || *got.Steps[1].From != 0 {
		t.Fatalf("normalised %+v %v", got.Steps, err)
	}
}
