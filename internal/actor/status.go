package actor

import (
	"time"

	"kitandbard/internal/yoto"
)

func applyStatus(s State, u statusUpdate, at time.Time) State {
	applyIdentity(&s.identity, u)
	if u.Card != nil {
		s.changeCard(*u.Card, at)
	}
	if u.Presence != nil {
		set(&s.presence, presence(*u.Presence), at)
		s.updateSlot(*u.Presence, at)
	}
	// Alarm sounds are technically card IDs but are not the last family card.
	// Unknown event sources cannot establish that distinction before status.
	s.rememberCard(at)
	if u.Playback != nil {
		s.applyPlaybackStatus(*u.Playback, at)
	}
	if u.Battery != nil {
		setPercent(&s.battery, *u.Battery, at)
	}
	if u.UserVolume != nil {
		setPercent(&s.volume, *u.UserVolume, at)
	}
	applyStatusFlags(&s, u, at)
	s = applyPower(s, u.powerStatus, at)
	if u.hasData() {
		s.observed = at
	}
	return s
}

func applyIdentity(id *Identity, u statusUpdate) {
	if u.Model != nil {
		id.Model = *u.Model
	}
	if u.Firmware != nil {
		id.Firmware = *u.Firmware
	}
}

func applyStatusFlags(s *State, u statusUpdate, at time.Time) {
	if u.Charging != nil {
		s.charging = reading[bool]{}
		if *u.Charging == 0 || *u.Charging == 1 {
			set(&s.charging, *u.Charging == 1, at)
		}
	}
	if u.Day != nil {
		// -1 was seen once and is not understood: it clears the reading rather than guess.
		s.dayMode = reading[bool]{}
		if *u.Day == 0 || *u.Day == 1 {
			set(&s.dayMode, *u.Day == 1, at)
		}
	}
}

// PlayingHeldFor is how long a "playing" reading outlasts a status reply that does not say
// playing. A playing player sends events every 5 seconds and announces a pause or stop at
// once; a stream card's status reports 2 while it plays. Without this, each
// such reply ended the play in history and its "unknown" asked for status again.
const PlayingHeldFor = 15 * time.Second

func (s *State) applyPlaybackStatus(value int, at time.Time) {
	if value == yoto.PlayingActive {
		set(&s.playback, "playing", at)
		return
	}
	// A playing stream sends events only when asked, and every status reply between them
	// says 2, so a hold of seconds lapsed and the Players page showed
	// it as not playing. While the last events for this card said playing and streaming, a
	// 2 renews them and the track they named; a pause, stop or track change is its own event.
	if value == yoto.PlayingStream && fresh(s.playback, at) && s.playback.value == "playing" && fresh(s.streaming, at) && s.streaming.value {
		s.renewStream(at)
		return
	}
	// Zero cannot distinguish paused from stopped. Preserve an unexpired
	// explicit event, without renewing its clock, when the card is unchanged.
	if value == 0 && fresh(s.playback, at) && (s.playback.value == "paused" || s.playback.value == "stopped") {
		return
	}
	// The same for a recent "playing" (the card is unchanged: changeCard clears playback).
	if s.playback.value == "playing" && !at.Before(s.playback.at) && at.Sub(s.playback.at) <= PlayingHeldFor {
		return
	}
	set(&s.playback, "unknown", at)
}

// renewStream keeps the readings of a stream that is still playing, without their values
// changing, so the stream's clock and titles last as long as its status replies do.
func (s *State) renewStream(at time.Time) {
	for _, r := range []*reading[string]{&s.playback, &s.chapter, &s.chapterTitle, &s.track, &s.trackTitle} {
		renew(r, at)
	}
	renew(&s.streaming, at)
	if s.lastStream.card == s.card.value {
		s.lastStream.seen = at
	}
}

func (s *State) updateSlot(value int, at time.Time) {
	switch value {
	case yoto.CardNone:
		s.slotCard = ""
	case yoto.CardPhysical:
		if fresh(s.card, at) && s.card.value != "" {
			s.slotCard = s.card.value
		}
	}
	// Remote, button and alarm playback can override a card still in the slot.
}

func (s *State) rememberCard(at time.Time) {
	if fresh(s.card, at) && s.card.value != "" && fresh(s.presence, at) && (s.presence.value == "physical" || s.presence.value == "remote") {
		s.lastCard = s.card.value
		s.lastCardVersion = s.cardVersion
	}
}

func (u statusUpdate) hasData() bool {
	return u.Model != nil || u.Firmware != nil || u.Card != nil || u.Presence != nil || u.Playback != nil || u.Battery != nil || u.UserVolume != nil || u.Charging != nil
}

func presence(value int) string {
	switch value {
	case yoto.CardPhysical:
		return "physical"
	case yoto.CardRemote:
		return "remote"
	case yoto.CardAlarm:
		return "alarm"
	case yoto.CardNone:
		return "none"
	default:
		return "unknown"
	}
}

func setPercent(dst *reading[int64], value int, at time.Time) {
	*dst = reading[int64]{}
	if value >= 0 && value <= 100 {
		set(dst, int64(value), at)
	}
}
