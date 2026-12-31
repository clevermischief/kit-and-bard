package actor

import (
	"context"
	"time"

	"kitandbard/internal/yoto"
)

// While a browser has the Players page open, quiet players are asked for news.
// A player that is on but idle sends nothing by itself, and the regular
// asks (events every 295 seconds) are further apart than the 150 seconds a
// reply keeps it online, so its tile read "Off or asleep" about half the time.
const (
	// WatchAskEvery is how long a watched player may stay quiet before it is
	// asked again. It is under FreshFor, so a player that answers stays online.
	WatchAskEvery = 2 * time.Minute
	// watchArrivalSpacing joins page openings this close together into one ask.
	watchArrivalSpacing = 15 * time.Second
	// watchAskLimit stops asking a player that has not answered this many asks
	// in a row (it is asleep or off), until the next page opening.
	watchAskLimit = 3
)

// watchAsks is one session's record of the asks it sent because the page was
// open. It is pure: the session supplies the time and what it last heard.
type watchAsks struct {
	seen   uint64    // the last page opening acted on
	asked  time.Time // the last ask, including the one sent on connecting
	streak int       // asks since the player was last heard
}

// newWatchAsks counts the requests a new session sends on connecting as its
// first ask, and the page openings so far as already seen.
func newWatchAsks(arrivals uint64, now time.Time) watchAsks {
	return watchAsks{seen: arrivals, asked: now, streak: 1}
}

// due reports whether to ask the player now. watching says whether any browser
// holds the player stream; arrivals grows with each new one; heard is when the
// player last sent anything (zero if never).
func (w *watchAsks) due(watching bool, arrivals uint64, heard, now time.Time) bool {
	if !heard.Before(w.asked) {
		w.streak = 0 // heard since the last ask
	}
	opened := arrivals != w.seen
	w.seen = arrivals
	if opened {
		w.streak = 0 // a new page opening gives an asleep player another try
	}
	if !watching || (!heard.IsZero() && now.Sub(heard) < WatchAskEvery) {
		return false
	}
	spacing := WatchAskEvery
	if opened {
		spacing = watchArrivalSpacing
	}
	if now.Sub(w.asked) < spacing || w.streak >= watchAskLimit {
		return false
	}
	w.streak++
	w.asked = now
	return true
}

// askWatched sends one events request when due. Whatever the player sends back
// renews its online state; a reply after a longer silence also starts the full
// refresh a waking player gets. A playing stream is asked as if watched: it
// sends events only when asked, and Herald callers read it with no page open.
func (p *Pool) askWatched(ctx context.Context, conn Connection, asks *watchAsks, state State) error {
	watching, arrivals := p.watching()
	now := p.opts.Now()
	if !asks.due(watching || streamPlaying(state, now), arrivals, watchHeard(state, now), now) {
		return nil
	}
	return sendBounded(ctx, conn, yoto.EventsRequest())
}

// watchHeard is when the player last sent the news a watched page needs. With a card in
// it, that is its last track report: a paused player keeps sending status packets, which
// say neither paused nor which chapter, so without an ask its playback, chapter and track
// lapse to unknown after FreshFor and the jukebox and Players page grey their buttons.
func watchHeard(s State, now time.Time) time.Time {
	heard := s.lastPacket
	if fresh(s.card, now) && s.card.value != "" && s.track.at.Before(heard) {
		heard = s.track.at
	}
	return heard
}

// streamPlaying reports whether the player's last events said a stream is playing.
func streamPlaying(s State, now time.Time) bool {
	return fresh(s.streaming, now) && s.streaming.value && fresh(s.playback, now) && s.playback.value == "playing"
}

func (p *Pool) watching() (bool, uint64) {
	if p.opts.Watching == nil {
		return false, 0
	}
	return p.opts.Watching()
}
