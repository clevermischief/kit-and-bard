package actor

import "time"

// ServiceHeardFor is how long a connected service's word that it is sending a player its
// stream keeps the player online. The session watcher reads every 5 seconds, so a
// few missed reads do not drop it.
const ServiceHeardFor = 30 * time.Second

// serviceHeard is a connected service's word that it was sending one track's stream address
// to a listener that was reading it, at a moment on this process's clock.
type serviceHeard struct {
	card, chapter, track string
	at                   time.Time
}

// StreamHeard passes on a connected service's word that the stream address on this player's
// track has a listener. A player can go quiet on its control connection for minutes
// while it goes on fetching the stream, and without this its tile lapsed to "unknown" and
// the stream's clock started again. It never blocks: a word arriving while the last one is
// still waiting is dropped, and the next read brings another.
func (p *Pool) StreamHeard(player, card, chapter, track string) {
	p.mu.Lock()
	news := p.streamNews[player]
	p.mu.Unlock()
	if news == nil {
		return
	}
	select {
	case news <- serviceHeard{card: card, chapter: chapter, track: track, at: p.opts.Now()}:
	default:
	}
}

func (p *Pool) openStreamNews(id string) chan serviceHeard {
	news := make(chan serviceHeard, 1)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.streamNews[id] = news
	return news
}

func (p *Pool) closeStreamNews(id string, news chan serviceHeard) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.streamNews[id] == news {
		delete(p.streamNews, id)
	}
}

// applyServiceHeard renews a stream the player last said it was playing, when the service
// is sending that same track. It never starts a play, never undoes a pause or stop the
// player reported, and never brings back readings that have already lapsed.
func applyServiceHeard(s State, h serviceHeard) State {
	if s.disconnected || !streamPlaying(s, h.at) || !fresh(s.card, h.at) || !fresh(s.track, h.at) ||
		s.card.value != h.card || s.chapter.value != h.chapter || s.track.value != h.track {
		return s
	}
	s.serviceHeard = h.at
	for _, r := range []*reading[string]{&s.card, &s.presence} {
		renew(r, h.at)
	}
	s.renewStream(h.at)
	return s
}

// serviceHears reports whether a service heard the player's stream recently enough to
// count the player as online.
func serviceHears(s State, now time.Time) bool {
	return !s.serviceHeard.IsZero() && !now.Before(s.serviceHeard) && now.Sub(s.serviceHeard) < ServiceHeardFor
}

// lastHeard is the latest word that the player was awake: its own last packet, or a
// service sending it its stream.
func lastHeard(s State) time.Time {
	if s.serviceHeard.After(s.lastPacket) {
		return s.serviceHeard
	}
	return s.lastPacket
}

// renew moves a fresh reading's time on to at, never back.
func renew[T any](r *reading[T], at time.Time) {
	if fresh(*r, at) && at.After(r.at) {
		r.at = at
	}
}
