package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

// A player streaming through a connected service went quiet on its control connection for
// minutes while it went on fetching the stream: the tile lapsed and the stream clock started
// again. The service's word keeps the stream as the player last told it.
func TestAServiceSendingTheStreamKeepsAQuietPlayerPlaying(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0,"playingStatus":0}}`, at.Add(-2*time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":0}}`, at.Add(-time.Second))
	s = receive(t, s, yoto.TopicEvents, resumeStreamEvent, at)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":2}}`, at.Add(time.Second))
	heard := func(s State, after time.Duration) State {
		return applyServiceHeard(s, serviceHeard{card: "CardA", chapter: "02", track: "01", at: at.Add(after)})
	}
	kept := s
	for after := 5 * time.Second; after <= 10*time.Minute; after += 5 * time.Second {
		kept = heard(kept, after)
	}
	now := at.Add(10*time.Minute + 20*time.Second)
	view := Project(kept, now)
	equal(t, view.Connection, "online")
	equal(t, view.Playback, "playing")
	equal(t, view.CardID, "CardA")
	equal(t, view.CardPresence, "physical")
	equal(t, view.PlaybackSource, "physical")
	equal(t, view.TrackKey, "01")
	equal(t, view.StreamingSince, at.UnixMilli())
	equal(t, view.LastMessageAt, at.Add(time.Second).UnixMilli())

	// The player speaking again after the quiet spell is not a waking player: where its
	// card came from is kept.
	back := receive(t, kept, yoto.TopicEvents, resumeStreamEvent, now)
	equal(t, Project(back, now).PlaybackSource, "physical")
	equal(t, Project(back, now).PlaybackStartedAt, view.PlaybackStartedAt)
	equal(t, Project(back, now).InsertionObservedAt, view.InsertionObservedAt)
	equal(t, Project(back, now).StreamingSince, at.UnixMilli())

	// Once the service stops hearing it, the usual lapse follows.
	equal(t, Project(kept, at.Add(10*time.Minute+ServiceHeardFor)).Connection, "offline")
	equal(t, Project(s, now).Connection, "offline")
}

func TestAServiceWordNeverChangesWhatThePlayerSaid(t *testing.T) {
	at := time.Unix(1800000000, 0)
	playing := receive(t, New(Identity{}), yoto.TopicEvents, resumeStreamEvent, at)
	for _, tc := range []struct {
		name  string
		state State
		word  serviceHeard
	}{
		{name: "another track", state: playing, word: serviceHeard{card: "CardA", chapter: "03", track: "01", at: at.Add(time.Minute)}},
		{name: "another card", state: playing, word: serviceHeard{card: "CardB", chapter: "02", track: "01", at: at.Add(time.Minute)}},
		{name: "paused", word: serviceHeard{card: "CardA", chapter: "02", track: "01", at: at.Add(time.Minute)},
			state: receive(t, playing, yoto.TopicEvents, `{"playbackStatus":"paused"}`, at.Add(30*time.Second))},
		{name: "already lapsed", state: playing, word: serviceHeard{card: "CardA", chapter: "02", track: "01", at: at.Add(FreshFor)}},
		{name: "disconnected", state: Disconnected(playing), word: serviceHeard{card: "CardA", chapter: "02", track: "01", at: at.Add(time.Minute)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after := applyServiceHeard(tc.state, tc.word)
			if !after.serviceHeard.IsZero() || after.playback != tc.state.playback || after.track != tc.state.track {
				t.Fatalf("the word changed the state: %+v", after.playback)
			}
		})
	}
}

func TestStreamHeardReachesOnlyAConnectedPlayer(t *testing.T) {
	now := time.Unix(1800000000, 0)
	pool := &Pool{opts: PoolOptions{Now: func() time.Time { return now }}, streamNews: map[string]chan serviceHeard{}}
	pool.StreamHeard("nobody", "CardA", "02", "01") // no session: nothing to do, nothing blocks
	news := pool.openStreamNews("player")
	pool.StreamHeard("player", "CardA", "02", "01")
	pool.StreamHeard("player", "CardA", "02", "01") // the first is still waiting: dropped
	got := <-news
	equal(t, got, serviceHeard{card: "CardA", chapter: "02", track: "01", at: now})
	pool.closeStreamNews("player", news)
	pool.StreamHeard("player", "CardA", "02", "01")
	if len(news) != 0 {
		t.Fatal("a closed session was sent news")
	}
}
