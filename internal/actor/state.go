// Package actor contains the pure player projection and its owned MQTT runtime.
package actor

import "time"

// FreshFor is the rulebook's wake-up/online window, not an upstream guarantee.
const FreshFor = 150 * time.Second

// BatteryFreshFor keeps battery and charging readings for longer: they arrive only in
// status replies (asked every five minutes) and change slowly, so dropping them after
// FreshFor blanked the gauge between replies.
const BatteryFreshFor = 15 * time.Minute

// Identity comes from discovery or an explicitly synthetic replay fixture.
type Identity struct {
	ID, Name, Model, Firmware string
}

type reading[T any] struct {
	value T
	at    time.Time
}

func fresh[T any](r reading[T], now time.Time) bool { return freshWithin(r, now, FreshFor) }

func freshWithin[T any](r reading[T], now time.Time, window time.Duration) bool {
	return !r.at.IsZero() && !now.Before(r.at) && now.Sub(r.at) < window
}

// State is an immutable value. Apply returns a new state and never modifies an
// input packet. Hidden fields prevent consumers from retaining mutable pointers.
type State struct {
	identity             Identity
	lastPacket, observed time.Time
	// serviceHeard is when a connected service last said it was sending this player's
	// playing stream.
	serviceHeard                 time.Time
	card, presence, playback     reading[string]
	chapter, chapterTitle, track reading[string]
	trackTitle                   reading[string]
	position, duration, battery  reading[int64]
	volume                       reading[int64]
	volumeMax                    reading[int64] // the limit in force, in steps
	charging                     reading[bool]
	dayMode                      reading[bool] // true in day mode (status `day`)
	power                        reading[Power]
	sleepActive                  reading[bool]
	sleepSeconds                 reading[int64]
	streaming                    reading[bool]
	streamSince                  time.Time
	lastStream                   streamMark
	lastCard                     string
	slotCard                     string
	cardVersion, lastCardVersion string
	disconnected                 bool
	session                      bool
	observations                 uint64
	origin                       playbackOrigin
	playCandidate                playCandidate
	insertion                    time.Time
	slotKnown                    bool
}

// New creates an unobserved player; discovery alone does not prove connectivity.
func New(identity Identity) State { return State{identity: identity} }

// Apply accepts a successfully decoded packet at its local receipt time.
// Older receipts are ignored. The player's eventUtc is deliberately unused.
func Apply(s State, p Packet, received time.Time) State {
	if p.Retained || !validReceipt(s, p, received) {
		return s
	}
	if !s.lastPacket.IsZero() && received.Sub(lastHeard(s)) >= FreshFor {
		s.resetPlaybackSource()
		s.slotCard = ""
		s.power.value.Headphones, s.power.value.Bluetooth = nil, nil
	}
	before := s
	s.lastPacket = received
	s.disconnected = false
	switch p.kind {
	case "data/status":
		if p.status.hasData() {
			s.observations++
		}
		s = applyStatus(s, p.status, received)
	case "data/events":
		if eventHasData(p.events) {
			s.observations++
		}
		s = applyEvents(s, p.events, received)
	}
	s.observeSlot(before, p, received)
	s.attributePlayback(before, received)
	return s
}

// Disconnected removes current playback evidence without losing card history.
// Only a new valid, non-retained packet can promote this state online again.
func Disconnected(s State) State {
	s.resetPlaybackSource()
	s.power.value.Headphones, s.power.value.Bluetooth = nil, nil
	s.session = false
	s.disconnected = true
	// Keep the last update time for diagnostics. A new session must establish
	// its own control revision and volume before an absolute step is safe.
	s.observations = 0
	s.volume, s.volumeMax = reading[int64]{}, reading[int64]{}
	s.card, s.presence, s.playback = reading[string]{}, reading[string]{}, reading[string]{}
	s.clearTrack()
	s.sleepActive, s.sleepSeconds = reading[bool]{}, reading[int64]{}
	return s
}

func validReceipt(s State, p Packet, received time.Time) bool {
	return (p.kind == "data/status" || p.kind == "data/events" || p.kind == "response") && !received.IsZero() && (s.lastPacket.IsZero() || !received.Before(s.lastPacket))
}

func set[T any](dst *reading[T], value T, at time.Time) { *dst = reading[T]{value: value, at: at} }

func (s *State) changeCard(id string, at time.Time) {
	if id == "none" {
		id = ""
	}
	if id == "" && s.card.value == "" && fresh(s.card, at) {
		s.keepInactiveEvidence()
	} else if id != s.card.value || !fresh(s.card, at) {
		s.clearTrack()
		s.presence = reading[string]{}
		s.playback = reading[string]{}
	} else if !s.presence.at.IsZero() {
		// The same card, reported without a break: where it came from (slot or remote) can
		// only change with a new card, and presence arrives only in status replies (every
		// five minutes), so it is renewed with the card. Without this a playing stream lost
		// its card and controls for half of every five minutes.
		s.presence.at = at
	}
	if id != s.card.value {
		s.cardVersion = ""
	}
	set(&s.card, id, at)
}

// Stop events and empty-slot status can arrive in either order. Keep
// only compatible evidence on its original clock. A stop alone says
// nothing about the slot, and status zero cannot establish a stop.
func (s *State) keepInactiveEvidence() {
	s.clearTrack()
	if s.presence.value != "none" {
		s.presence = reading[string]{}
	}
	if s.playback.value != "stopped" {
		s.playback = reading[string]{}
	}
}

func (s *State) clearTrack() {
	s.chapter, s.chapterTitle = reading[string]{}, reading[string]{}
	s.track, s.trackTitle = reading[string]{}, reading[string]{}
	s.position, s.duration = reading[int64]{}, reading[int64]{}
	s.streaming, s.streamSince = reading[bool]{}, time.Time{}
}
