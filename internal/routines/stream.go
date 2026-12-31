package routines

import "time"

// Natural breaks in a stream. A stream can be one long track, so the player reports
// nothing when a chapter ends. When a connected service says which chapter the sound is in,
// the end of that chapter is the break. A stream nobody reports chapters for has a break
// after every ten minutes of play.

const (
	// streamBreak is how long a stream with no known chapters plays before a break.
	streamBreak = 10 * time.Minute
	// followsWithin is how long after a chapter ended inside a stream the player's move to
	// the next chapter's own address still belongs to that end. Kit & Bard makes that move
	// itself, so it is neither a second break nor the child's skip.
	followsWithin = 30 * time.Second
)

// StreamPart is where a connected service last said the sound of a stream is.
type StreamPart struct {
	Number   int   // the chapter or track, counted from 1; 0 when nobody says
	Position int64 // seconds into it, as of At
	Length   int64 // seconds; 0 when unknown
	Rate     float64
	At       time.Time
}

// change is how playback moved on since the last look.
type change int

const (
	changeNone    change = iota
	changeBreak          // a track or chapter ended and the next began, or ten minutes passed
	changeSkip           // someone moved on before the end
	changeUnclear        // another track, with nothing known about how long the last one was
	changeMoved          // the same stream went on from somewhere else
)

// progress compares the player with where it was last seen.
func (m *machine) progress() change {
	if m.sameTrack() {
		return m.streamChange()
	}
	s := &m.run.S
	switch {
	case s.Stream && !s.PartAt.IsZero() && m.now.Before(s.PartAt.Add(followsWithin)):
		return changeMoved
	case s.Length > 0 && !m.nearEnd():
		return changeSkip
	case s.Length > 0 || s.Stream:
		return changeBreak
	default:
		return changeUnclear
	}
}

// streamChange is what happened inside one stream's track.
func (m *machine) streamChange() change {
	s, p := &m.run.S, m.in.Player
	if !p.Stream {
		return changeNone
	}
	if part := p.Part.Number; part > 0 && s.Part > 0 && part != s.Part {
		if part > s.Part && (s.Length == 0 || m.nearEnd()) {
			return changeBreak
		}
		return changeMoved
	}
	if p.Part.Number > 0 || s.Part > 0 || !m.due() {
		return changeNone
	}
	if p.Playback == "playing" {
		return changeBreak
	}
	s.Deadline = m.now.Add(streamBreak)
	return changeNone
}

func (m *machine) sameTrack() bool {
	return m.in.Player.ChapterKey == m.run.S.Chapter && m.in.Player.TrackKey == m.run.S.Track
}

// due reports whether the step's own deadline has come.
func (m *machine) due() bool {
	return !m.run.S.Deadline.IsZero() && !m.now.Before(m.run.S.Deadline)
}

// looks reports whether this input can show a break: a report, or the ten minutes of a
// stream being over.
func (m *machine) looks() bool {
	return m.in.Kind == InputObserve || (m.in.Kind == InputTick && m.due())
}

// rebase goes on from where the player is now.
func (m *machine) rebase() {
	s, p := &m.run.S, m.in.Player
	if s.Stream || p.Stream {
		s.Deadline = time.Time{}
		if !m.sameTrack() {
			s.Position, s.Length, s.SeenAt = 0, 0, time.Time{}
			s.Part, s.PartAt, s.Rate = 0, time.Time{}, 0
		}
	}
	s.Chapter, s.Track = p.ChapterKey, p.TrackKey
	m.position(p)
}

// place records where a stream is; false when the player's own position is what counts.
func (m *machine) place(p Player) bool {
	s := &m.run.S
	if !p.Stream && s.Stream {
		s.Deadline = time.Time{}
	}
	s.Stream = p.Stream
	switch {
	case !p.Stream:
		return false
	case p.Part.Number > 0:
		if s.Part > 0 && s.Part != p.Part.Number {
			s.PartAt = m.now
		}
		s.Part, s.Position, s.Length, s.SeenAt, s.Rate = p.Part.Number, p.Part.Position, p.Part.Length, p.Part.At, p.Part.Rate
		s.Deadline = time.Time{}
		return true
	case s.Part > 0:
		return true // the service is quiet for a moment; its chapters still count
	}
	if s.Deadline.IsZero() {
		s.Deadline = m.now.Add(streamBreak)
	}
	return false
}
