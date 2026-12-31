package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

const resumeStreamEvent = `{"cardId":"CardA","chapterKey":"02","trackKey":"01","streaming":true,"playbackStatus":"playing"}`

// Where a card came from arrives only in status replies (every five minutes); a playing
// stream's events every two minutes keep it, so its controls stay on.
func TestSameCardKeepsItsPresence(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicEvents, resumeStreamEvent, at)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":2,"playingStatus":2}}`, at.Add(time.Second))
	for _, minutes := range []int{2, 4, 6} {
		s = receive(t, s, yoto.TopicEvents, resumeStreamEvent, at.Add(time.Duration(minutes)*time.Minute))
	}
	now := at.Add(6*time.Minute + 10*time.Second)
	equal(t, Project(s, now).CardPresence, "remote")
	if presenceMissing(s, now) {
		t.Fatal("presence reported missing")
	}
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardB","playbackStatus":"playing"}`, now)
	equal(t, Project(s, now).CardPresence, "unknown")
	if !presenceMissing(s, now) {
		t.Fatal("a new card's presence must be asked for")
	}
}

// A stream heard again on the same track after a lost connection keeps its start; a pause
// in between, another track or a long silence starts the clock again.
func TestStreamClockResumesAfterAShortLapse(t *testing.T) {
	at := time.Unix(1800000000, 0)
	start := receive(t, New(Identity{}), yoto.TopicEvents, resumeStreamEvent, at)
	for _, tc := range []struct {
		name  string
		after time.Duration
		edit  func(State) State
		event string
		want  time.Time
	}{
		{name: "reconnected", after: 11 * time.Minute, edit: Disconnected, event: resumeStreamEvent, want: at},
		{name: "too long", after: StreamResumeWithin + time.Second, edit: Disconnected, event: resumeStreamEvent},
		{name: "paused between", after: 5 * time.Minute, event: resumeStreamEvent, edit: func(s State) State {
			return receive(t, s, yoto.TopicEvents, `{"playbackStatus":"paused"}`, at.Add(time.Minute))
		}},
		{name: "another track", after: 5 * time.Minute, edit: Disconnected,
			event: `{"cardId":"CardA","chapterKey":"03","trackKey":"01","streaming":true,"playbackStatus":"playing"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := at.Add(tc.after)
			s := receive(t, tc.edit(start), yoto.TopicEvents, tc.event, now)
			want := tc.want
			if want.IsZero() {
				want = now
			}
			equal(t, Project(s, now).StreamingSince, want.UnixMilli())
		})
	}
}
