package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestDayModeComesFromStatusAndLastsLikeTheBattery(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "invented"}), yoto.TopicStatus, `{"status":{"batteryLevel":80,"day":0}}`, at)
	if v := Project(s, at); v.DayMode == nil || *v.DayMode {
		t.Fatalf("night mode not read: %v", v.DayMode)
	}
	// Events keep the session alive between status replies; the mode outlives FreshFor.
	s = receive(t, s, yoto.TopicEvents, `{"volume":5,"volumeMax":11}`, at.Add(4*time.Minute))
	if v := Project(s, at.Add(4*time.Minute)); v.DayMode == nil || v.VolumeMax == nil || *v.VolumeMax != 11 {
		t.Fatalf("mode %v, max %v", v.DayMode, v.VolumeMax)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"day":1}}`, at.Add(5*time.Minute))
	if v := Project(s, at.Add(5*time.Minute)); v.DayMode == nil || !*v.DayMode {
		t.Fatalf("day mode not read: %v", v.DayMode)
	}
	if v := Project(s, at.Add(5*time.Minute+BatteryFreshFor)); v.DayMode != nil {
		t.Fatal("a mode older than BatteryFreshFor was kept")
	}
	// The unexplained -1 clears the reading instead of guessing.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"day":-1}}`, at.Add(6*time.Minute))
	if v := Project(s, at.Add(6*time.Minute)); v.DayMode != nil {
		t.Fatalf("day -1 read as %v", *v.DayMode)
	}
}
