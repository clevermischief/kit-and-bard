package actor

import (
	"errors"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestExactVolumeIsInternalAndLandsOnTheStep(t *testing.T) {
	if ValidControlAction(ActionVolumeSet) {
		t.Fatal("exact volume listed as a dashboard action")
	}
	level := int64(5)
	for _, bad := range []ControlRequest{
		{Action: ActionVolumeSet},
		{Action: ActionVolumeSet, Level: new(int64(17))},
		{Action: ActionVolumeSet, Level: &level, Seconds: new(int64(1))},
		{Action: "pause", Level: &level},
	} {
		if ValidControlRequest(bad) {
			t.Fatalf("accepted %+v", bad)
		}
	}
	view := Snapshot{Connection: "online", ControlRevision: "current"}
	command, err := PlanControl(view, ControlRequest{Action: ActionVolumeSet, Revision: "current", Level: &level})
	want, _ := yoto.SetVolume(VolumePercent(level))
	got, _ := command.Payload()
	body, _ := want.Payload()
	if err != nil || command.Name != "volume/set" || string(got) != string(body) {
		t.Fatalf("command %v %v", command.Name, err)
	}
	if _, err := PlanControl(view, ControlRequest{Action: ActionVolumeSet, Revision: "old", Level: &level}); !errors.Is(err, ErrControlChanged) {
		t.Fatalf("stale revision: %v", err)
	}
}

func TestEventsCarryTheVolumeMaximumInForce(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, controlState(t, at), yoto.TopicEvents, `{"volume":7,"volumeMax":7}`, at.Add(time.Second))
	view := controlProjection(s, at.Add(time.Second), "session")
	if view.VolumeMax == nil || *view.VolumeMax != 7 || view.VolumeStep == nil || *view.VolumeStep != 7 {
		t.Fatalf("max %v step %v", view.VolumeMax, view.VolumeStep)
	}
	s = receive(t, s, yoto.TopicEvents, `{"volumeMax":40}`, at.Add(2*time.Second))
	if v := controlProjection(s, at.Add(2*time.Second), "session").VolumeMax; v == nil || *v != 7 {
		t.Fatal("out-of-range maximum replaced the last good one")
	}
}
