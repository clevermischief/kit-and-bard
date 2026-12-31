package routines

import (
	"testing"
	"time"
)

// streaming puts the player on a stream track. Players report no length for one.
func (d *driver) streaming(chapter string) {
	d.playing("c1", chapter, "01", 0, 0)
	d.player.Duration, d.player.Stream = nil, true
}

// part is what a connected service says: the chapter, and how far into its ten minutes.
func (d *driver) part(number int, position time.Duration) {
	d.player.Part = StreamPart{Number: number, Position: int64(position / time.Second), Length: 600, Rate: 1, At: d.now}
}

func (d *driver) paused(used int) {
	d.t.Helper()
	d.ok()
	d.player.Playback, d.player.Position = "paused", ptr(int64(1500)) // seconds since the stream began
	d.observe()
	if d.run.S.Phase != "await_play" || d.run.S.Used != used {
		d.t.Fatalf("state %+v", d.run.S)
	}
}

func streamPauses(t *testing.T) *driver {
	t.Helper()
	d := newDriver(t, []Step{{Type: StepPauses, Pauses: 2, Seconds: 600}}, false)
	d.streaming("01")
	return d
}

// A book that is one long stream: the end of a chapter is the break, however long the
// chapter is, and ten minutes mean nothing.
func TestPausesAtTheChaptersOfAStream(t *testing.T) {
	d := streamPauses(t)
	d.part(3, 0)
	d.player.Part.Length = 1500
	if d.observe() != nil || !NextWake(d.run).IsZero() {
		t.Fatalf("a stream with chapters waits for a time: %+v", d.run.S)
	}
	d.advance(11 * time.Minute)
	if d.tick() != nil || d.observe() != nil {
		t.Fatal("paused in the middle of a chapter")
	}
	d.advance(14 * time.Minute)
	d.part(4, time.Second)
	d.expect(d.observe(), "pause")
	d.paused(1)
	// Play goes on from the pause: starting the stream's track again would lose the place.
	d.player.Playback, d.player.Part = "playing", StreamPart{}
	if c := d.observe(); c != nil || d.run.S.Phase != "follow" {
		t.Fatalf("after play: %+v, %+v", c, d.run.S)
	}
	d.part(4, 2*time.Second)
	d.observe()
	d.advance(598 * time.Second)
	d.part(5, 0)
	d.expect(d.observe(), "pause")
}

// Moving to another chapter by hand is not the end of one, and a service that goes quiet
// does not turn a book with chapters into one without.
func TestAStreamMovedByHandOrGoneQuietIsNotABreak(t *testing.T) {
	d := streamPauses(t)
	d.part(3, 0)
	d.observe()
	d.advance(time.Minute)
	for _, to := range []int{9, 2} {
		d.part(to, 0)
		if d.observe() != nil || d.run.S.Part != to {
			t.Fatalf("moved to %d: %+v", to, d.run.S)
		}
	}
	d.player.Part = StreamPart{}
	d.observe()
	if !NextWake(d.run).IsZero() {
		t.Fatalf("waits for a time in a book with chapters: %+v", d.run.S)
	}
	d.advance(30 * time.Minute)
	if d.tick() != nil || d.observe() != nil {
		t.Fatal("ten minutes counted in a book with chapters")
	}
	// Paused at the service near the end of a chapter, the clock stands still.
	d.part(2, 9*time.Minute)
	d.player.Part.Rate = 0
	d.observe()
	d.advance(5 * time.Minute)
	d.part(3, 0)
	if d.observe() != nil {
		t.Fatal("a chapter that stood still has not ended")
	}
}

// A stream nobody reports chapters for has a break after ten minutes of play.
func TestPausesEveryTenMinutesWithoutChapters(t *testing.T) {
	d := streamPauses(t)
	d.observe()
	if wake := NextWake(d.run); !wake.Equal(d.now.Add(10 * time.Minute)) {
		t.Fatalf("wakes at %s", wake)
	}
	d.advance(10*time.Minute - time.Second)
	if d.tick() != nil || d.observe() != nil {
		t.Fatal("paused early")
	}
	d.advance(time.Second)
	d.expect(d.tick(), "pause")
	d.paused(1)
	d.player.Playback = "playing"
	d.observe()
	// The child pauses: nothing is due while it is paused, and the ten minutes start again.
	d.advance(9 * time.Minute)
	d.player.Playback = "paused"
	d.observe()
	d.advance(5 * time.Minute)
	if wake := NextWake(d.run); !wake.After(d.now) {
		t.Fatalf("the clock would spin: wakes at %s, now %s", wake, d.now)
	}
	d.player.Playback = "playing"
	d.observe()
	d.advance(9 * time.Minute)
	if d.tick() != nil {
		t.Fatal("the pause was counted as play")
	}
	d.advance(time.Minute)
	d.expect(d.tick(), "pause")
}

// Audio files never use the ten minutes: their tracks have ends of their own.
func TestALongTrackIsNotAStream(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPauses, Pauses: 2, Seconds: 600}}, false)
	d.playing("c1", "01", "01", 0, 3600)
	d.observe()
	d.advance(20 * time.Minute)
	if !NextWake(d.run).IsZero() || d.tick() != nil || d.observe() != nil {
		t.Fatalf("a file was paused after ten minutes: %+v", d.run.S)
	}
}

func playStream(t *testing.T, scope string) *driver {
	t.Helper()
	d := newDriver(t, []Step{{Type: StepPlay, CardID: "c1", ChapterKey: "01", TrackKey: "01", Scope: scope, Wait: true}}, false)
	d.expect(d.observe(), "card_start")
	d.ok()
	d.streaming("01")
	return d
}

func TestPlayAChapterOfAStream(t *testing.T) {
	d := playStream(t, ScopeChapter)
	d.part(3, 0)
	d.observe()
	d.advance(10 * time.Minute)
	d.part(4, 0)
	d.expect(d.observe(), "stop")

	d = playStream(t, ScopeChapter) // nobody reports chapters
	d.observe()
	d.advance(10 * time.Minute)
	d.expect(d.tick(), "stop")

	d = playStream(t, ScopeCard)
	d.observe()
	d.advance(10 * time.Minute)
	if d.tick() != nil || !NextWake(d.run).After(d.now) {
		t.Fatalf("the whole card has no break: %+v", d.run.S)
	}
	d.status(StatusRunning, "")
}

// A parent's pause holds the ten minutes without waking the loop over and over.
func TestAParentsPauseHoldsTheTenMinutes(t *testing.T) {
	d := playStream(t, ScopeChapter)
	d.observe()
	d.apply(Input{Kind: InputParent, Action: "pause"})
	d.player.Playback = "paused"
	d.observe()
	d.advance(10 * time.Minute)
	if d.tick() != nil || !NextWake(d.run).After(d.now) {
		t.Fatalf("state %+v", d.run.S)
	}
	d.status(StatusRunning, "")
}

// A card with an address for each chapter: the routine took the end of a chapter for the
// child skipping, because a stream has no length, and gave up.
func TestAStreamCardGoingToItsNextChapterIsNotASkip(t *testing.T) {
	for name, said := range map[string]bool{"with a service": true, "without": false} {
		d := playStream(t, ScopeCard)
		if said {
			d.part(1, 0)
		}
		d.observe()
		d.advance(10 * time.Minute)
		d.streaming("02") // the player went on by itself
		d.player.Part = StreamPart{}
		d.observe()
		if d.run.Status != StatusRunning {
			t.Fatalf("%s: %s", name, d.run.Detail)
		}
	}
	// The sound passes the chapter's end first and Kit & Bard moves the player after it.
	d := playStream(t, ScopeCard)
	d.part(1, 0)
	d.observe()
	d.advance(10 * time.Minute)
	d.part(2, 0)
	d.observe()
	d.advance(4 * time.Second)
	d.streaming("02")
	d.player.Part = StreamPart{}
	d.observe()
	d.status(StatusRunning, "")
	// The child's own skip still wins.
	d.part(2, 20*time.Second)
	d.observe()
	d.advance(time.Minute)
	d.streaming("03")
	d.observe()
	d.status(StatusYielded, "skipped_on_player")
}

// The end of one chapter is one pause, also when the player is moved to the next address.
func TestAChapterEndCountsOnce(t *testing.T) {
	d := streamPauses(t)
	d.part(1, 0)
	d.observe()
	d.advance(10 * time.Minute)
	d.part(2, 0)
	d.expect(d.observe(), "pause")
	d.paused(1)
	d.player.Playback, d.player.Part = "playing", StreamPart{}
	d.observe()
	d.part(2, time.Second)
	d.observe()
	d.advance(3 * time.Second)
	d.streaming("02")
	if d.observe() != nil || d.run.S.Used != 1 {
		t.Fatalf("paused twice for one chapter: %+v", d.run.S)
	}
}
