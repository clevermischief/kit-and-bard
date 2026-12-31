package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestAmbiguousStatusDoesNotEraseOrRenewExplicitPause(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicEvents, `{"cardId":"CardA","playbackStatus":"paused"}`, at)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":0}}`, at.Add(time.Second))
	equal(t, Project(s, at.Add(time.Second)).Playback, "paused")
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":0}}`, at.Add(140*time.Second))
	equal(t, Project(s, at.Add(150*time.Second)).Playback, "unknown")
	s = receive(t, s, yoto.TopicEvents, `{"playbackStatus":"paused"}`, at.Add(151*time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardB","cardInserted":1,"playingStatus":0}}`, at.Add(152*time.Second))
	equal(t, Project(s, at.Add(152*time.Second)).Playback, "unknown")
}

// A stream card's status reports playingStatus 2 while its events say playing. The status reply must not turn a recent "playing" into "unknown", which split
// history rows and asked for status again.
func TestStatusDoesNotInterruptRecentPlaying(t *testing.T) {
	at := time.Unix(1800000000, 0)
	playing := `{"cardId":"CardA","chapterKey":"daily","trackKey":"1","position":51,"playbackStatus":"playing"}`
	s := receive(t, New(Identity{}), yoto.TopicEvents, playing, at)
	for _, value := range []string{"2", "0"} {
		s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":3,"playingStatus":`+value+`}}`, at.Add(4*time.Second))
		view := Project(s, at.Add(4*time.Second))
		equal(t, view.Playback, "playing")
		equal(t, view.PlaybackObservedAt, at.UnixMilli())
	}
	// Without events, a status that does not say playing wins once the hold has passed.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":3,"playingStatus":2}}`, at.Add(PlayingHeldFor+time.Second))
	equal(t, Project(s, at.Add(PlayingHeldFor+time.Second)).Playback, "unknown")
	// A different card is never held over.
	s = receive(t, s, yoto.TopicEvents, playing, at.Add(20*time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardB","cardInserted":3,"playingStatus":0}}`, at.Add(21*time.Second))
	equal(t, Project(s, at.Add(21*time.Second)).Playback, "unknown")
}

// A playing stream sends events only when asked and status replies with 2 between them
// on a v3. Each such reply keeps it playing and streaming, and the
// streaming clock does not restart; a card that was not streaming is not held this way.
func TestStreamStatusKeepsAStreamPlaying(t *testing.T) {
	at := time.Unix(1800000000, 0)
	event := `{"cardId":"CardA","chapterKey":"02","trackKey":"01","streaming":true,"playbackStatus":"playing"}`
	status := `{"status":{"activeCard":"CardA","cardInserted":2,"playingStatus":2}}`
	s := receive(t, New(Identity{}), yoto.TopicEvents, event, at)
	for _, seconds := range []int{60, 120, 180, 240} {
		now := at.Add(time.Duration(seconds) * time.Second)
		s = receive(t, s, yoto.TopicStatus, status, now)
		view := Project(s, now.Add(100*time.Second))
		equal(t, view.Playback, "playing")
		equal(t, view.StreamingSince, at.UnixMilli())
	}
	s = receive(t, s, yoto.TopicEvents, event, at.Add(250*time.Second))
	equal(t, Project(s, at.Add(250*time.Second)).StreamingSince, at.UnixMilli())
	// A pause arrives as an event, and the 2 after it does not bring playing back.
	s = receive(t, s, yoto.TopicEvents, `{"playbackStatus":"paused"}`, at.Add(260*time.Second))
	s = receive(t, s, yoto.TopicStatus, status, at.Add(290*time.Second))
	equal(t, Project(s, at.Add(290*time.Second)).Playback, "unknown")

	plain := receive(t, New(Identity{}), yoto.TopicEvents, `{"cardId":"CardA","playbackStatus":"playing"}`, at)
	plain = receive(t, plain, yoto.TopicStatus, status, at.Add(60*time.Second))
	equal(t, Project(plain, at.Add(60*time.Second)).Playback, "unknown")
}
