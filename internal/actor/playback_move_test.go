package actor

import (
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

// What a player said while Kit & Bard followed a book from the card in its
// slot into the next chapter: the chapter Kit & Bard started, the card still called
// physical, and most of a minute later the same card called remote. Sent as navigation,
// the move counts no Play and the play keeps the source and start the card gave it.
func TestKitAndBardsOwnMoveKeepsThePlaysSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		before, after, sends := followedPlay(t, true)
		if after.PlaybackSource != "physical" || after.PlaybackStartedAt != before.PlaybackStartedAt || after.PlaySendID != "" || sends != 0 {
			t.Fatalf("Kit & Bard's own move made a new play: source %q, started %d then %d, %d sends", after.PlaybackSource, before.PlaybackStartedAt, after.PlaybackStartedAt, sends)
		}
	})
}

// The same reports without a move of Kit & Bard's identify a new remote start.
func TestARemoteStartOfTheCardInTheSlotIsStillANewPlay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		before, after, _ := followedPlay(t, false)
		if after.PlaybackSource != RemoteStart || after.PlaybackStartedAt == before.PlaybackStartedAt {
			t.Fatalf("a start from elsewhere was taken for the same play: source %q", after.PlaybackSource)
		}
	})
}

// followedPlay plays the card in the slot into its second chapter, with or without Kit &
// Bard moving the player there. It returns the play before and after, and the Plays counted.
func followedPlay(t *testing.T, moved bool) (before, after Snapshot, sends int64) {
	t.Helper()
	f, opts := poolOptions()
	var counted atomic.Int64
	opts.PlaySent = func(PlaySend) { counted.Add(1) }
	opts.AllowStart = func(yoto.CardSelection) bool { return true }
	connections := instrumentCommands(&opts)
	pool, stop := startControlPool(t, opts)
	defer stop()
	time.Sleep(50 * time.Millisecond)
	synctest.Wait()
	session, conn := <-f.dialed, <-connections
	say := func(topic yoto.Topic, payload string, wait time.Duration) Snapshot {
		time.Sleep(wait)
		for len(session.connection.sent) > 0 {
			<-session.connection.sent
		}
		session.delivery.Packet(topic, []byte(payload), false)
		synctest.Wait()
		return f.current(t)
	}
	say(yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":2}}`, 0)
	before = say(yoto.TopicEvents, `{"cardId":"CardA","chapterKey":"01","trackKey":"01","playbackStatus":"playing","streaming":true}`, time.Second)
	if before.PlaybackSource != "physical" || before.PlaybackStartedAt == 0 {
		t.Fatalf("the card in the slot was not the source: %#v", before)
	}
	if moved {
		request := ControlRequest{Action: "card_navigate", Revision: before.ControlRevision,
			Start: &yoto.CardSelection{CardID: "CardA", ChapterKey: "02", TrackKey: "01", Revision: strings.Repeat("a", 64)}}
		if err := pool.Command(t.Context(), "invented", request); err != nil {
			t.Fatal(err)
		}
		<-conn.mutations
	}
	say(yoto.TopicEvents, `{"cardId":"CardA","chapterKey":"02","trackKey":"01","playbackStatus":"playing","streaming":true}`, 4*time.Second)
	say(yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":2}}`, 7*time.Second)
	after = say(yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":2,"playingStatus":2}}`, 40*time.Second)
	if after.CardPresence != "remote" || after.Playback != "playing" || after.ChapterKey != "02" {
		t.Fatalf("the player's own words were lost: %#v", after)
	}
	return before, after, counted.Load()
}
