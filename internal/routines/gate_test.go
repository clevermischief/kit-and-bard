package routines

import (
	"strings"
	"testing"
	"time"
)

func pausesDriver(t *testing.T, pauses int) *driver {
	t.Helper()
	d := newDriver(t, []Step{{Type: StepPauses, Pauses: pauses, Seconds: 600}, {Type: StepStop}}, false)
	d.playing("c1", "01", "01", 0, 120)
	d.observe()
	return d
}

// trackEnds moves the player on to the next track, as at the natural end of one.
func (d *driver) trackEnds(track string) *Command {
	d.advance(120 * time.Second)
	d.playing("c1", "01", track, 0, 120)
	return d.observe()
}

func TestPausesBetweenTracks(t *testing.T) {
	d := pausesDriver(t, 2)
	d.expect(d.trackEnds("02"), "pause")
	d.ok()
	d.player.Playback, d.player.Position = "paused", ptr(int64(0))
	d.observe()
	if d.run.S.Phase != "await_play" {
		t.Fatalf("phase %s", d.run.S.Phase)
	}
	// The child presses play: listen on, pause again at the next track end.
	d.advance(2 * time.Minute)
	d.playing("c1", "01", "02", 0, 120)
	d.observe()
	d.expect(d.trackEnds("03"), "pause")
	d.ok()
	d.player.Playback, d.player.Position = "paused", ptr(int64(2))
	d.observe()
	// Pressed play after a pause that came 2 s in: the track starts from the beginning.
	d.advance(time.Minute)
	d.playing("c1", "01", "03", 2, 120)
	c := d.observe()
	d.expect(c, "card_start")
	if !c.FromStart || c.TrackKey != "03" {
		t.Fatalf("restart %+v", c)
	}
	d.expect(d.ok(), "stop") // all pauses used: next step
	// The run reads as a timeline: what happened, each with its time.
	want := []string{"listening", "paused:1", "play_pressed", "paused:2", "play_pressed", "all_pauses_used"}
	if got := noteCodes(d.run.Notes); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("notes %v", got)
	}
	for _, n := range d.run.Notes {
		if n.At == 0 {
			t.Fatalf("untimed note %+v", n)
		}
	}
}

func TestPausesIgnoreSkipsAndChildPause(t *testing.T) {
	d := pausesDriver(t, 1)
	d.advance(20 * time.Second)
	d.playing("c1", "01", "02", 0, 120) // skipped 20 s into a 120 s track
	if d.observe() != nil || d.run.S.Used != 0 {
		t.Fatal("a skip was paused")
	}
	d.advance(10 * time.Second)
	d.player.Playback = "paused" // the child pauses: no pause used, idle clock runs
	d.observe()
	if d.run.S.Used != 0 || d.run.S.IdleUntil.IsZero() {
		t.Fatalf("state %+v", d.run.S)
	}
	d.advance(5 * time.Minute)
	d.playing("c1", "01", "02", 30, 120)
	d.observe()
	if !d.run.S.IdleUntil.IsZero() {
		t.Fatal("playing again did not clear the idle clock")
	}
}

func TestPausesEndings(t *testing.T) {
	d := pausesDriver(t, 3)
	d.trackEnds("02")
	d.ok()
	d.player.Playback = "paused"
	d.observe()
	d.advance(600 * time.Second)
	d.tick()
	d.status(StatusDone, "play_not_pressed")

	d = pausesDriver(t, 3)
	d.player.Online = false
	d.observe()
	d.advance(idleLimit)
	d.tick()
	d.status(StatusDone, "no_listening")

	d = pausesDriver(t, 3)
	d.playing("c2", "01", "01", 0, 120)
	d.observe()
	d.status(StatusYielded, "card_switched")

	d = newDriver(t, []Step{{Type: StepPauses, Pauses: 1, Seconds: 60}}, false)
	d.observe() // nothing playing
	d.advance(startGrace)
	d.tick()
	d.status(StatusSkipped, "not_in_use")
}

// A player that is on but idle at the routine's time gets nothing sent; listening that
// starts within the grace is followed as usual.
func TestPausesWaitForListening(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPauses, Pauses: 1, Seconds: 60}}, false)
	d.player.Playback = "paused" // a card left paused is not in use
	d.player.CardID = "c1"
	if d.observe() != nil || d.run.S.Phase != "await_card" {
		t.Fatalf("idle player: %+v", d.run.S)
	}
	d.advance(startGrace - time.Minute)
	d.playing("c1", "01", "01", 0, 120)
	d.observe()
	if d.run.S.Phase != "follow" {
		t.Fatalf("phase %s", d.run.S.Phase)
	}
	d.expect(d.trackEnds("02"), "pause")
}

// A pause the player keeps refusing is not a failure: the step waits for listening again.
func TestPausesRefusedPauseWaitsAgain(t *testing.T) {
	d := pausesDriver(t, 2)
	d.expect(d.trackEnds("02"), "pause")
	d.player.Playback = "stopped" // on, but nothing to pause
	for range maxRetries + 1 {
		d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultRetry}})
		d.observe()
	}
	if d.run.Status != StatusRunning || d.run.S.Phase != "await_card" || d.run.S.Used != 0 {
		t.Fatalf("run %s state %+v", d.run.Status, d.run.S)
	}
	if got := noteCodes(d.run.Notes); strings.Join(got, ",") != "listening,pause_refused" {
		t.Fatalf("notes %+v", d.run.Notes)
	}
	d.advance(startGrace)
	d.tick()
	d.status(StatusSkipped, "not_in_use")
}

func TestPausesStartAfterDelay(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPauses, Pauses: 1, Seconds: 60, After: 900}}, false)
	d.observe()
	d.advance(time.Minute)
	d.playing("c1", "01", "01", 0, 1200)
	d.observe()
	if d.run.S.Phase != "after" || d.run.S.Card != "c1" {
		t.Fatalf("state %+v", d.run.S)
	}
	d.advance(14 * time.Minute)
	d.tick()
	if d.run.S.Phase != "follow" {
		t.Fatalf("phase %s", d.run.S.Phase)
	}
}

func TestPauseNeverConfirmed(t *testing.T) {
	d := pausesDriver(t, 1)
	d.trackEnds("02")
	d.ok()
	d.advance(startTimeout)
	d.tick()
	d.status(StatusFailed, "did_not_pause")
}

func noteCodes(notes []Note) []string {
	codes := make([]string, 0, len(notes))
	for _, n := range notes {
		if n.Value != "" {
			codes = append(codes, n.Code+":"+n.Value)
		} else {
			codes = append(codes, n.Code)
		}
	}
	return codes
}
