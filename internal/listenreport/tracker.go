package listenreport

import (
	"kitandbard/internal/actor"
)

// A stretch is one span of playing one track of one card on one player: from a start to a
// pause, a stop, the card coming out or a gap, cut every five minutes. Positions are seconds
// within the track. An inferred stretch runs from where a card was last seen to where it is
// seen again, further on, after the player was out of reach.
type stretch struct {
	player, card      string
	chapter, track    string
	started, ended    int64 // Unix ms
	from, to          float64
	heard             float64
	seq               int
	inferred          bool
	waiting           bool   // its card's body could not be read; said once
	toChapter, track2 string // an inferred stretch's far end
}

// sighting is where a card was when its last stretch ended.
type sighting struct {
	card, chapter, track string
	pos                  float64
	at                   int64
}

type playerTrack struct {
	open    *stretch
	lastAt  int64
	lastPos float64
	away    bool // seen out of reach since the last stretch
	last    *sighting
}

// Update follows the players' own reports. It does no I/O: MQTT publication never waits on
// it. Closed stretches wait in memory until Run reports them.
func (r *Reporter) Update(status string, snapshots []actor.Snapshot) {
	if r == nil || status != "ready" { // nil: an install that reports nothing
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range snapshots {
		p := r.players[v.Player.ID]
		if p == nil {
			p = &playerTrack{}
			r.players[v.Player.ID] = p
		}
		r.observe(p, v)
	}
}

func (r *Reporter) observe(p *playerTrack, v actor.Snapshot) {
	if v.Connection != "online" {
		r.close(p)
		p.away = true
		return
	}
	at := v.PositionObservedAt
	if v.Playback != "playing" || v.CardID == "" || v.Position == nil || v.CardPresence == "alarm" || at == 0 {
		if v.Playback != "playing" && v.Playback != "unknown" {
			r.close(p)
		}
		return
	}
	if at <= p.lastAt {
		return // the same report again
	}
	pos := float64(*v.Position)
	if r.continues(p, v, pos, at) {
		p.open.heard += min(max(0, pos-p.lastPos), float64(at-p.lastAt)/1000+2)
		p.open.to, p.open.ended = pos, at
		if p.open.ended-p.open.started >= segment.Milliseconds() {
			r.emit(*p.open)
			next := *p.open
			next.started, next.from, next.heard, next.seq = at, pos, 0, p.open.seq+1
			p.open = &next
		}
	} else {
		r.close(p)
		r.start(p, v, pos, at)
	}
	p.lastAt, p.lastPos = at, pos
}

// continues reports whether a report carries on the open stretch: the same track, playing
// on at about normal speed, not moved back and not skipped far ahead.
func (r *Reporter) continues(p *playerTrack, v actor.Snapshot, pos float64, at int64) bool {
	o := p.open
	if o == nil || o.card != v.CardID || o.chapter != v.ChapterKey || o.track != v.TrackKey {
		return false
	}
	elapsed := float64(at-p.lastAt) / 1000
	return elapsed < actorGap && pos >= p.lastPos-2 && pos-p.lastPos <= elapsed+10
}

// actorGap is the longest silence between two reports of one stretch, in seconds.
const actorGap = 330

// start opens a stretch, after an inferred one when the player was out of reach and the
// same card comes back further on.
func (r *Reporter) start(p *playerTrack, v actor.Snapshot, pos float64, at int64) {
	if p.away && p.last != nil && p.last.card == v.CardID {
		r.emit(stretch{player: v.Player.ID, card: v.CardID, chapter: p.last.chapter, track: p.last.track, from: p.last.pos,
			toChapter: v.ChapterKey, track2: v.TrackKey, to: pos, started: p.last.at, ended: at, inferred: true})
	}
	p.away = false
	p.open = &stretch{player: v.Player.ID, card: v.CardID, chapter: v.ChapterKey, track: v.TrackKey, started: at, ended: at, from: pos, to: pos}
}

// close ends the open stretch and remembers where the card was.
func (r *Reporter) close(p *playerTrack) {
	if p.open == nil {
		return
	}
	if p.open.heard > 0 {
		r.emit(*p.open)
	}
	p.last = &sighting{card: p.open.card, chapter: p.open.chapter, track: p.open.track, pos: p.open.to, at: p.open.ended}
	p.open = nil
}

// emit keeps a stretch to report; the oldest goes when too many wait. The caller holds mu.
func (r *Reporter) emit(s stretch) {
	if len(r.pending) >= maxPending {
		r.pending = r.pending[1:]
	}
	r.pending = append(r.pending, s)
}
