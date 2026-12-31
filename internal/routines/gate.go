package routines

import (
	"strconv"
	"time"
)

// idleLimit: with the player off, paused by the child or not playing this long, pauses
// between tracks count as done (the child went to sleep).
const idleLimit = 30 * time.Minute

// startGrace: at the routine's time the player must be in use (playing a card). If nothing
// plays within this long, the routine did not run on that player: it
// sends nothing to a player that is on but idle.
const startGrace = 15 * time.Minute

// Pauses between tracks: optionally after a delay, the
// player is paused each time a track ends, up to Pauses times. After each pause the child
// has Seconds to press play, or the routine ends. A skip is ignored (the next track that
// finishes is paused); a pause by the child neither uses up a pause nor starts the clock.
// In a stream a track's end is a chapter's, or ten minutes (see stream.go).
// A different card ends the routine. If the card plays again within idleLimit it carries on.

func (m *machine) beginPauses(step Step) bool {
	s, p := &m.run.S, m.in.Player
	if p.Online && p.Playback == "playing" {
		s.Card = p.CardID
	}
	if step.After > 0 {
		s.Phase, s.Deadline = "after", m.now.Add(time.Duration(step.After)*time.Second)
		return false
	}
	m.findCard(step)
	return false
}

func (m *machine) findCard(step Step) {
	s, p := &m.run.S, m.in.Player
	switch {
	case s.Card == "" || !p.Online:
		s.Phase, s.Deadline = "await_card", m.now.Add(startGrace)
	case p.Playback == "paused":
		// Already paused when the step began: the time to press play runs, as after our pause.
		m.awaitPlay(step)
	default:
		m.note("listening", "")
		m.followTracks()
	}
}

func (m *machine) followTracks() {
	s := &m.run.S
	s.Phase, s.Deadline, s.IdleUntil = "follow", time.Time{}, time.Time{}
	s.Chapter, s.Track = m.in.Player.ChapterKey, m.in.Player.TrackKey
	s.Position, s.Length, s.SeenAt = 0, 0, time.Time{}
	s.Part, s.PartAt, s.Rate, s.Inside = 0, time.Time{}, 0, false
	m.position(m.in.Player)
}

func (m *machine) awaitPlay(step Step) {
	s := &m.run.S
	s.Phase, s.Deadline = "await_play", m.now.Add(time.Duration(step.Seconds)*time.Second)
}

func (m *machine) playingCard() bool {
	p := m.in.Player
	return p.Online && p.CardID != "" && p.CardID == m.run.S.Card && p.Playback == "playing"
}

// cardSwitched ends the run when a different card is in the player.
func (m *machine) cardSwitched() bool {
	p, card := m.in.Player, m.run.S.Card
	if card != "" && p.CardID != "" && p.CardID != card {
		m.finish(StatusYielded, "card_switched")
		return true
	}
	return false
}

func (m *machine) runPauses(step Step) {
	if m.cardSwitched() {
		return
	}
	switch m.run.S.Phase {
	case "after":
		m.delay(step)
	case "await_card":
		m.awaitCard()
	case "follow":
		m.watchTracks()
	case "pausing":
		m.pausing(step)
	case "await_play":
		m.waitForPlay(step)
	case "restarting":
		if m.sent {
			m.afterPlay(step)
		}
	}
}

func (m *machine) cardStarted() bool {
	p := m.in.Player
	return p.Online && p.CardID != "" && p.Playback == "playing"
}

// delay waits out "start after", noting the card that starts meanwhile.
func (m *machine) delay(step Step) {
	s := &m.run.S
	if s.Card == "" && m.cardStarted() {
		s.Card = m.in.Player.CardID
	}
	if !m.now.Before(s.Deadline) {
		m.findCard(step)
	}
}

func (m *machine) awaitCard() {
	if m.cardStarted() {
		m.run.S.Card = m.in.Player.CardID
		m.note("listening", "")
		m.followTracks()
	} else if !m.now.Before(m.run.S.Deadline) {
		m.finish(StatusSkipped, "not_in_use")
	}
}

func (m *machine) watchTracks() {
	s, p := &m.run.S, m.in.Player
	if !m.playingCard() {
		s.Deadline = time.Time{} // a stream's ten minutes start again with the next play
		if s.IdleUntil.IsZero() {
			s.IdleUntil = m.now.Add(idleLimit)
		}
		if !m.now.Before(s.IdleUntil) {
			m.finish(StatusDone, "no_listening")
		}
		return
	}
	if !s.IdleUntil.IsZero() { // playing again (the child woke up): follow from here
		m.note("listening", "")
		m.followTracks()
		return
	}
	if !m.looks() {
		return
	}
	switch m.progress() {
	case changeNone:
		m.position(p)
		return
	case changeMoved:
		m.rebase()
		return
	case changeSkip: // wait for the end of this track
		m.followTracks()
		return
	case changeBreak, changeUnclear:
	}
	// A track finished and the next one has just begun: pause it there.
	s.Inside = m.sameTrack()
	s.Used++
	s.Phase, s.Deadline = "pausing", m.now.Add(startTimeout)
	m.send(Command{Action: "pause"})
}

func (m *machine) pausing(step Step) {
	s, p := &m.run.S, m.in.Player
	if !s.Pending && s.Outbox == nil && p.Online && p.Playback == "paused" {
		s.Heard = 0
		if p.Position != nil && !s.Inside { // a stream goes on from where it was paused
			s.Heard = *p.Position
		}
		m.note("paused", strconv.Itoa(s.Used))
		m.awaitPlay(step)
		return
	}
	if !m.now.Before(s.Deadline) {
		m.finish(StatusFailed, "did_not_pause")
	}
}

func (m *machine) waitForPlay(step Step) {
	s, p := &m.run.S, m.in.Player
	if m.playingCard() {
		m.note("play_pressed", "")
		if s.Heard >= 1 && p.ChapterKey != "" && p.TrackKey != "" {
			// The pause came a moment into the track: start it again from the beginning.
			s.Phase, s.Deadline = "restarting", time.Time{}
			m.send(Command{Action: "card_start", CardID: s.Card, ChapterKey: p.ChapterKey, TrackKey: p.TrackKey, FromStart: true})
			return
		}
		m.afterPlay(step)
		return
	}
	if !m.now.Before(s.Deadline) {
		m.finish(StatusDone, "play_not_pressed")
	}
}

func (m *machine) afterPlay(step Step) {
	if m.run.S.Used >= step.Pauses {
		m.note("all_pauses_used", "")
		m.next()
		return
	}
	m.followTracks()
}
