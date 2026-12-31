package actor

import (
	"strconv"
	"time"

	"kitandbard/internal/yoto"
)

const playMatchWindow = 15 * time.Second

// RemoteStart means we saw an unmatched remote start. The player supplies no controller ID.
const RemoteStart = "remote_observed"

type PlaySend struct {
	ID, PlayerID, CardID string
	SentAt               int64
	Listener             int64 // the child a jukebox chose, or 0
}

type playbackOrigin struct {
	card, source, command string
	started, inserted     time.Time
	knownStart            bool
	// moved is set once Kit & Bard itself has moved the player within this play's card: Next,
	// Previous, a seek, or following a service's chapter. A player calls a card that a
	// command started remote, even while that card sits in its slot, so
	// from then on a remote reading says nothing about where the play came from.
	moved bool
}

type playCandidate struct {
	send           PlaySend
	start          time.Time
	chapter, track string
	ambiguous      bool
}

func (p *Pool) recordPlaySend(state State, mailbox *controlMailbox, request ControlRequest, started time.Time) State {
	state.noteMove(request)
	if request.Action != "card_start" || request.Start == nil {
		return state
	}
	mailbox.playSerial++
	send := PlaySend{ID: mailbox.nonce + ":" + strconv.FormatUint(mailbox.playSerial, 10),
		PlayerID: state.identity.ID, CardID: request.Start.CardID, SentAt: p.opts.Now().UnixMilli(), Listener: request.Listener}
	previous := state.playCandidate
	state.playCandidate = playCandidate{send: send, start: started, chapter: request.Start.ChapterKey, track: request.Start.TrackKey,
		ambiguous: !previous.start.IsZero() && started.Sub(previous.start) <= playMatchWindow}
	if p.opts.PlaySent != nil {
		p.opts.PlaySent(send)
	}
	return state
}

// noteMove remembers that Kit & Bard itself moved the player within the card it is playing.
// The move is navigation, not a Play: it adds no send and leaves the play's source alone.
func (s *State) noteMove(request ControlRequest) {
	if request.Action == "card_navigate" && request.Start != nil && s.origin.card != "" && s.origin.card == request.Start.CardID {
		s.origin.moved = true
	}
}

func (s *State) attributePlayback(before State, at time.Time) {
	if s.card.value == "" || s.playback.value == "stopped" {
		s.origin = playbackOrigin{}
		return
	}
	if s.playback.value != "playing" || !fresh(s.playback, at) || !fresh(s.card, at) {
		return
	}
	candidate := s.currentPlayCandidate(at)
	presenceChanged := changedPlaybackPresence(before, *s, at)
	trackChanged := candidate.trackChanged(before, *s)
	matches := candidate.matches(*s, at)
	boundary := s.origin.card != s.card.value || presenceChanged || (matches && trackChanged)
	if boundary {
		s.origin = playbackOrigin{card: s.card.value, started: at, knownStart: knownPlaybackStart(before, *s, at, presenceChanged)}
		if !candidate.start.IsZero() && !at.Before(candidate.start) {
			s.origin.knownStart = false
		}
	}
	s.resolvePlayCandidate(candidate, matches, at)
	s.resolvePlaybackSource(at)
}

func (s *State) currentPlayCandidate(at time.Time) playCandidate {
	if !s.playCandidate.start.IsZero() && at.Sub(s.playCandidate.start) > playMatchWindow {
		s.playCandidate = playCandidate{}
	}
	return s.playCandidate
}

func changedPlaybackPresence(before, after State, at time.Time) bool {
	if before.origin.moved && after.presence.value == "remote" {
		return false // Kit & Bard's own move made the player say so: the same play goes on
	}
	return before.origin.source != "" && fresh(before.presence, at) && fresh(after.presence, at) &&
		before.presence.value != after.presence.value && (after.presence.value == "physical" || after.presence.value == "remote")
}

func knownPlaybackStart(before, after State, at time.Time, presenceChanged bool) bool {
	return !before.disconnected && !before.lastPacket.IsZero() && at.Sub(before.lastPacket) < FreshFor &&
		(before.playback.value == "stopped" || before.card.value != "" && before.card.value != after.card.value || presenceChanged)
}

func (s *State) resolvePlayCandidate(candidate playCandidate, matches bool, at time.Time) {
	if candidate.start.IsZero() || s.origin.started.Before(candidate.start) || at.Before(candidate.start) {
		return
	}
	physical := s.presence.value == "physical" && !s.presence.at.Before(s.origin.started)
	if matches && !candidate.ambiguous && !physical {
		s.origin.command = candidate.send.ID
	}
	// A split event can report confirmed playback before the chapter and track.
	if matches || candidate.send.CardID != s.card.value || physical || candidate.ambiguous {
		s.playCandidate = playCandidate{}
	}
}

func (c playCandidate) trackChanged(before, after State) bool {
	return c.chapter != "" && c.track != "" && before.chapter.value != "" && before.track.value != "" &&
		(before.chapter.value != after.chapter.value || before.track.value != after.track.value)
}

func (c playCandidate) matches(s State, at time.Time) bool {
	return !c.start.IsZero() && !at.Before(c.start) && s.card.value == c.send.CardID &&
		!s.playback.at.Before(c.start) &&
		(c.chapter == "" || c.chapter == s.chapter.value && c.track == s.track.value)
}

func (s *State) resolvePlaybackSource(at time.Time) {
	if !fresh(s.presence, at) {
		return
	}
	if s.presence.at.Before(s.origin.started) && !s.recentInsertionForPlay() {
		return
	}
	switch s.presence.value {
	case "physical":
		s.origin.source, s.origin.command = "physical", ""
		if s.slotCard == s.card.value {
			s.origin.inserted = s.insertion
		}
	case "remote":
		switch {
		case s.origin.command != "":
			s.origin.source = "kit_and_bard"
		case s.origin.moved:
			// The play keeps the source it had before Kit & Bard moved the player.
		case s.origin.knownStart:
			s.origin.source = RemoteStart
		default:
			s.origin.source = "remote_unknown"
		}
	}
}

func (s *State) recentInsertionForPlay() bool {
	return s.presence.value == "physical" && s.origin.command == "" && s.slotCard == s.card.value &&
		!s.insertion.IsZero() && s.insertion.Equal(s.presence.at) && s.origin.started.Sub(s.insertion) <= StatusAfterChange
}

func (s *State) observeSlot(before State, packet Packet, at time.Time) {
	if packet.kind != yoto.TopicStatus || packet.status.Presence == nil {
		return
	}
	if *packet.status.Presence == yoto.CardNone {
		s.slotKnown, s.insertion = true, time.Time{}
	}
	if *packet.status.Presence == yoto.CardPhysical && s.slotCard != "" {
		if before.slotKnown && before.slotCard != s.slotCard {
			s.insertion = at
		}
		s.slotKnown = true
	}
}

func (s *State) resetPlaybackSource() {
	s.origin, s.playCandidate = playbackOrigin{}, playCandidate{}
	s.slotKnown, s.insertion = false, time.Time{}
}
