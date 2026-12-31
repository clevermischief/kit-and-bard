package actor

import (
	"errors"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func controlState(t *testing.T, at time.Time) State {
	t.Helper()
	return receive(t, New(Identity{ID: "invented"}), yoto.TopicStatus,
		`{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":5,"userVolume":50}}`, at)
}

func TestControlGuardFreshnessAndSessionIsolation(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := controlState(t, at)
	view := controlProjection(s, at, "process-session-1")
	if len(view.ControlRevision) != 64 || !view.PlaybackControllable || view.VolumeStep == nil || *view.VolumeStep != 8 {
		t.Fatal("fresh controls unavailable")
	}
	other := controlProjection(s, at, "process-session-2")
	if other.ControlRevision == view.ControlRevision {
		t.Fatal("command guard survived a reconnect/restart")
	}
	s.cardVersion = "metadata-only"
	if controlProjection(s, at, "process-session-1").ControlRevision != view.ControlRevision {
		t.Fatal("metadata rotated command guard")
	}
	s = receive(t, s, yoto.TopicResponse, `{"status":{"card-pause":"OK"}}`, at.Add(time.Second))
	if controlProjection(s, at.Add(time.Second), "process-session-1").ControlRevision != view.ControlRevision {
		t.Fatal("ACK rotated data observation guard")
	}
	quiet := controlProjection(s, at.Add(2*time.Minute), "process-session-1")
	if !quiet.PlaybackControllable || quiet.VolumeStep == nil || !quiet.CanRefresh {
		t.Fatal("a quiet player lost its controls")
	}
	if quiet.ControlRevision != view.ControlRevision {
		t.Fatal("time passing pretended to be a new data report")
	}
	if _, err := PlanControl(quiet, ControlRequest{Action: "pause", Revision: quiet.ControlRevision}); err != nil {
		t.Fatal("quiet player refused pause", err)
	}
}

func TestVolumePercentLandsOnTheRequestedStep(t *testing.T) {
	// The player takes floor(percent x 16 / 100) (protocol reference 2.1).
	for step := int64(0); step <= 16; step++ {
		if got := int64(VolumePercent(step)) * 16 / 100; got != step {
			t.Fatalf("step %d sent as %d%% lands on %d", step, VolumePercent(step), got)
		}
	}
}

func TestVolumeControlsOnlyMoveOneObservedStep(t *testing.T) {
	for step := int64(0); step <= 16; step++ {
		view := Snapshot{Connection: "online", ControlRevision: "current", VolumeStep: &step}
		for _, sample := range []struct {
			action string
			delta  int64
		}{{"volume_up", 1}, {"volume_down", -1}} {
			command, err := PlanControl(view, ControlRequest{Action: sample.action, Revision: "current"})
			target := step + sample.delta
			if target < 0 || target > 16 {
				if !errors.Is(err, ErrControlChanged) {
					t.Fatal("out-of-range volume accepted")
				}
				continue
			}
			expected, _ := yoto.SetVolume(VolumePercent(target))
			actual, _ := command.Payload()
			want, _ := expected.Payload()
			if err != nil || command.Name != "volume/set" || string(actual) != string(want) {
				t.Fatal("volume command jumped beyond a single step")
			}
		}
	}
}

func TestControlPlanRejectsUnknownStaleAndAlarmPlayback(t *testing.T) {
	view := Snapshot{Connection: "online", ControlRevision: "current", PlaybackControllable: true, Playback: "playing"}
	if _, err := PlanControl(view, ControlRequest{Action: "card/start", Revision: "current"}); !errors.Is(err, ErrControlInvalid) {
		t.Fatal("arbitrary command admitted")
	}
	if _, err := PlanControl(view, ControlRequest{Action: "pause", Revision: "stale"}); !errors.Is(err, ErrControlChanged) {
		t.Fatal("stale guard admitted")
	}
	view.PlaybackControllable = false
	view.CardPresence = "alarm"
	if _, err := PlanControl(view, ControlRequest{Action: "resume", Revision: "current"}); !errors.Is(err, ErrControlUnavailable) {
		t.Fatal("unsupported alarm transport admitted")
	}
	view.Connection = "unknown"
	if _, err := PlanControl(view, ControlRequest{Action: "pause", Revision: "current"}); !errors.Is(err, ErrControlUnavailable) {
		t.Fatal("unknown player admitted")
	}
}
