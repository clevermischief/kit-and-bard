package routines

import "time"

// nearEnd: a track change this close to the end of a track is the track ending, not a skip.
const nearEnd = 12 * time.Second

func (m *machine) beginPlay(step Step) {
	c := Command{Action: "card_start", CardID: step.CardID, ChapterKey: step.ChapterKey, TrackKey: step.TrackKey}
	if step.Type == StepNext {
		c = Command{Action: "card_start", CardID: step.CardID, NextChapter: true}
	}
	s := &m.run.S
	s.Card, s.Chapter, s.Track = step.CardID, step.ChapterKey, step.TrackKey
	m.sendPhase(c)
}

func playScope(step Step) string {
	if step.Type == StepNext {
		return ScopeChapter
	}
	return step.Scope
}

func (m *machine) runPlay(step Step) {
	s, p := &m.run.S, m.in.Player
	switch s.Phase {
	case "send":
		if m.sent {
			m.played(step)
		}
	case "starting":
		if p.Online && p.CardID == s.Card && p.Playback == "playing" {
			s.Phase, s.Deadline = "playing", time.Time{}
			s.StartChapter, s.StartTrack = firstNonEmpty(s.Chapter, p.ChapterKey), firstNonEmpty(s.Track, p.TrackKey)
			s.Chapter, s.Track = p.ChapterKey, p.TrackKey
			m.position(p)
		} else if !m.now.Before(s.Deadline) {
			m.finish(StatusFailed, "card_did_not_start")
		}
	case "playing":
		if m.looks() {
			m.follow(step)
		}
	case "stopping":
		if m.sent {
			m.next()
		}
	}
}

// played handles the card start being handed over.
func (m *machine) played(step Step) {
	s := &m.run.S
	if m.finished {
		m.note("card_finished", step.CardID)
		m.next()
		return
	}
	if m.in.Result.ChapterKey != "" {
		s.Chapter, s.Track = m.in.Result.ChapterKey, m.in.Result.TrackKey
	}
	if !step.Wait {
		m.next()
		return
	}
	s.Phase, s.Deadline = "starting", m.now.Add(startTimeout)
}

// follow watches the playing card until the card, chapter or track ends, or the child
// changes it.
func (m *machine) follow(step Step) {
	s, p := &m.run.S, m.in.Player
	switch {
	case !p.Online:
		m.finish(StatusYielded, "player_off")
		return
	case p.CardID == "" || p.Playback == "stopped":
		m.ended(step)
		return
	case p.CardID != s.Card:
		m.finish(StatusYielded, "something_else")
		return
	}
	switch m.progress() {
	case changeNone:
		m.position(p)
		return
	case changeMoved:
		m.rebase()
		return
	case changeSkip, changeUnclear:
		if !m.quiet() {
			m.finish(StatusYielded, "skipped_on_player")
			return
		}
	case changeBreak:
	}
	if m.scopeEnded(step) {
		m.ended(step)
		return
	}
	m.rebase()
}

// scopeEnded reports whether what the step plays is over, now that playback moved on. A
// break inside a stream's one track ends a chapter or a track, never the whole card.
func (m *machine) scopeEnded(step Step) bool {
	s, p, scope := &m.run.S, m.in.Player, playScope(step)
	if m.sameTrack() {
		return scope != ScopeCard
	}
	return (scope == ScopeChapter && p.ChapterKey != s.StartChapter) ||
		(scope == ScopeTrack && (p.ChapterKey != s.StartChapter || p.TrackKey != s.StartTrack))
}

// ended finishes a play step. When a chapter or track ended and the card went on to the
// next one, it is stopped, unless the next step plays something anyway.
func (m *machine) ended(step Step) {
	if playScope(step) != ScopeCard && m.in.Player.Playback == "playing" && !m.nextPlays() {
		m.run.S.Phase = "stopping"
		m.send(Command{Action: "stop"})
		return
	}
	m.next()
}

func (m *machine) nextPlays() bool {
	i := m.run.Step + 1
	return i < len(m.run.Steps) && (m.run.Steps[i].Type == StepPlay || m.run.Steps[i].Type == StepNext)
}

// position records the last reported position and track length. In a stream whose chapters
// a service reports, they are the chapter's.
func (m *machine) position(p Player) {
	if m.place(p) {
		return
	}
	s := &m.run.S
	if p.Position != nil {
		s.Position, s.SeenAt = *p.Position, p.PositionAt
	}
	if p.Duration != nil {
		s.Length = *p.Duration
	}
}

// guess is the position now, from the last report and the time since while playing.
func (m *machine) guess() time.Duration {
	s := &m.run.S
	at := time.Duration(s.Position) * time.Second
	if !s.SeenAt.IsZero() && m.now.After(s.SeenAt) {
		since := m.now.Sub(s.SeenAt)
		if s.Part > 0 {
			since = time.Duration(float64(since) * s.Rate) // 0 while the service has it paused
		}
		at += since
	}
	return at
}

func (m *machine) nearEnd() bool {
	length := time.Duration(m.run.S.Length) * time.Second
	return length > 0 && m.guess() >= length-nearEnd
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
