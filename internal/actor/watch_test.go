package actor

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

var watchStart = time.Date(2026, 11, 18, 19, 0, 0, 0, time.UTC)

func TestWatchAskKeepsAnAnsweringPlayerOnline(t *testing.T) {
	if WatchAskEvery >= FreshFor {
		t.Fatal("a watched player that answers would still lapse to offline")
	}
	asks := newWatchAsks(0, watchStart)
	heard := watchStart
	for second := 1; second <= 3600; second++ {
		now := watchStart.Add(time.Duration(second) * time.Second)
		if asks.due(true, 0, heard, now) {
			heard = now.Add(500 * time.Millisecond) // the player answers
		}
		if now.Sub(heard) >= FreshFor {
			t.Fatalf("player read offline at %s while answering every ask", now.Sub(watchStart))
		}
	}
}

func TestWatchAskLeavesBusyAndUnwatchedPlayersAlone(t *testing.T) {
	asks := newWatchAsks(0, watchStart)
	for second := 1; second <= 600; second++ {
		now := watchStart.Add(time.Duration(second) * time.Second)
		// Playing: events arrive every five seconds.
		if asks.due(true, 0, now.Add(-time.Duration(second%5)*time.Second), now) {
			t.Fatal("asked a player that reports by itself")
		}
	}
	asks = newWatchAsks(0, watchStart)
	if asks.due(false, 1, time.Time{}, watchStart.Add(time.Hour)) {
		t.Fatal("asked with no browser watching")
	}
}

func TestWatchAskGivesUpOnAnAsleepPlayerUntilThePageOpensAgain(t *testing.T) {
	asks := newWatchAsks(0, watchStart)
	heard := watchStart.Add(-time.Hour)
	count := func(arrivals uint64, from, to time.Duration) int {
		n := 0
		for at := from; at <= to; at += time.Second {
			if asks.due(true, arrivals, heard, watchStart.Add(at)) {
				n++
			}
		}
		return n
	}
	// Connecting counted as the first ask; two more, then quiet.
	if n := count(0, time.Second, time.Hour); n != watchAskLimit-1 {
		t.Fatalf("asks to an asleep player = %d", n)
	}
	// A page opening asks at once, then gives up again.
	if n := count(1, time.Hour+time.Second, time.Hour+time.Second); n != 1 {
		t.Fatal("a page opening did not ask an asleep player")
	}
	if n := count(1, time.Hour+2*time.Second, 2*time.Hour); n != watchAskLimit-1 {
		t.Fatalf("asks after a page opening = %d", n)
	}
	// It wakes and is heard: asking resumes when it goes quiet again.
	heard = watchStart.Add(2*time.Hour + time.Second)
	if n := count(1, 2*time.Hour+2*time.Second, 2*time.Hour+WatchAskEvery+2*time.Second); n != 1 {
		t.Fatalf("asks after waking = %d", n)
	}
}

func TestWatchAskJoinsPageOpeningsCloseTogether(t *testing.T) {
	asks := newWatchAsks(0, watchStart)
	quiet := watchStart.Add(-time.Hour)
	at := watchStart.Add(time.Hour)
	if !asks.due(true, 1, quiet, at) {
		t.Fatal("page opening did not ask")
	}
	if asks.due(true, 2, quiet, at.Add(5*time.Second)) {
		t.Fatal("a reconnecting browser asked again within the spacing")
	}
	if !asks.due(true, 3, quiet, at.Add(watchArrivalSpacing)) {
		t.Fatal("a later page opening did not ask")
	}
}

// End to end with a fake broker: opening the page asks a quiet player at once,
// and its answer keeps it online while the page stays open.
func TestOpenPageAsksQuietPlayers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		var watching atomic.Bool
		var arrivals atomic.Uint64
		opts.Watching = func() (bool, uint64) { return watching.Load(), arrivals.Load() }
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		assertCommands(t, session.connection, []string{"events/request", "status/request"})
		session.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":80,"cardInserted":0,"activeCard":"none","playingStatus":0}}`), false)
		synctest.Wait()

		// Nobody watching: the idle player lapses to offline with nothing asked.
		time.Sleep(FreshFor + time.Second)
		synctest.Wait()
		assertNoCommand(t, session.connection)
		if f.current(t).Connection != "offline" {
			t.Fatal("idle player did not lapse")
		}

		arrivals.Store(1)
		watching.Store(true)
		time.Sleep(time.Second)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"events/request"})
		session.delivery.Packet(yoto.TopicResponse, []byte(`{"status":{"events/request":"OK"}}`), false)
		synctest.Wait()
		// Heard after a long silence: the refresh asks for everything.
		assertCommands(t, session.connection, []string{"events/request", "status/request"})
		if f.current(t).Connection != "online" {
			t.Fatal("answer did not bring the player online")
		}

		time.Sleep(WatchAskEvery + time.Second)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"events/request"})
		session.delivery.Packet(yoto.TopicResponse, []byte(`{"status":{"events/request":"OK"}}`), false)
		synctest.Wait()
		assertNoCommand(t, session.connection)
		if f.current(t).Connection != "online" {
			t.Fatal("watched player lapsed between asks")
		}
	})
}

// A paused player keeps sending status packets but no track news: it is still asked, so
// its playback, chapter and track do not lapse while a page watches it.
func TestWatchHeardFollowsTrackNewsWhileACardIsIn(t *testing.T) {
	var s State
	s.lastPacket = watchStart.Add(2 * time.Minute)
	set(&s.card, "card1", watchStart.Add(2*time.Minute))
	set(&s.track, "t1", watchStart)
	now := watchStart.Add(2*time.Minute + time.Second)
	if got := watchHeard(s, now); !got.Equal(watchStart) {
		t.Fatal("status packets hid stale track news", got)
	}
	asks := newWatchAsks(0, watchStart)
	if !asks.due(true, 0, watchHeard(s, now), now) {
		t.Fatal("a paused player with stale track news was not asked")
	}
	set(&s.card, "", now)
	if got := watchHeard(s, now); !got.Equal(s.lastPacket) {
		t.Fatal("no card: any packet is news", got)
	}
}

// A playing stream sends events only when asked, so it is asked with no page open; a
// stopped one is left alone.
func TestPlayingStreamIsAskedWithNoPageOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		assertCommands(t, session.connection, []string{"events/request", "status/request"})
		session.delivery.Packet(yoto.TopicEvents, []byte(`{"cardId":"CardA","chapterKey":"02","trackKey":"01","streaming":true,"playbackStatus":"playing"}`), false)
		synctest.Wait()
		drainCommands(session.connection)

		time.Sleep(WatchAskEvery + time.Second)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"events/request"})
		session.delivery.Packet(yoto.TopicEvents, []byte(`{"cardId":"CardA","chapterKey":"02","trackKey":"01","streaming":false,"playbackStatus":"stopped"}`), false)
		synctest.Wait()
		drainCommands(session.connection)

		time.Sleep(WatchAskEvery + time.Second)
		synctest.Wait()
		assertNoCommand(t, session.connection)
	})
}

func drainCommands(conn *fakeConnection) {
	for {
		select {
		case <-conn.sent:
		default:
			return
		}
	}
}
