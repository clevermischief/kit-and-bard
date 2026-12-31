package routines

import (
	"strconv"
	"time"
)

// limit caps a level at the player's maximum in force now. The player switches between
// its day and night maximum itself and reports the one in force (volumeMax).
func (m *machine) limit(level int) int {
	if top := m.in.Player.VolumeMax; top != nil && level > *top {
		return *top
	}
	return level
}

// capped is limit with a note on the run when the level was lowered.
func (m *machine) capped(level int) int {
	limited := m.limit(level)
	if limited != level {
		m.note("volume_limited", strconv.Itoa(limited))
	}
	return limited
}

// limitMoved reports that the player's maximum changed since the last report: the player
// then moves the volume itself (night starting), which is not the child's choice.
func (m *machine) limitMoved() bool {
	now, seen := m.in.Player.VolumeMax, m.run.Seen.Max
	return now != nil && (seen == nil || *seen != *now)
}

func (m *machine) beginVolume(step Step) bool {
	if m.run.ChildVolume {
		m.note("volume_kept", "")
		return true
	}
	m.sendPhase(Command{Action: "volume_set", Level: m.capped(step.Level)})
	return false
}

// beginRamp moves the volume one step at a time over the step's length, from its start
// level (or the current volume) to its level, up or down, within the player's maximum.
func (m *machine) beginRamp(step Step) bool {
	if m.run.ChildVolume {
		m.note("volume_kept", "")
		return true
	}
	current := m.in.Player.VolumeStep
	from := current
	if step.From != nil {
		start := m.limit(*step.From)
		from = &start
	}
	target := m.capped(step.Level)
	if from == nil || *from == target {
		m.sendPhase(Command{Action: "volume_set", Level: target})
		return false
	}
	s := &m.run.S
	s.Phase, s.From, s.Level = "ramp", *from, *from
	s.NextAt = m.now.Add(rampInterval(step.Seconds, *from, target))
	if current == nil || *current != *from {
		m.send(Command{Action: "volume_set", Level: *from})
	}
	return false
}

func rampInterval(seconds, from, to int) time.Duration {
	steps := to - from
	if steps < 0 {
		steps = -steps
	}
	if steps == 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Duration(seconds) * time.Second / time.Duration(steps)
}

func (m *machine) runRamp(step Step) {
	s, p := &m.run.S, m.in.Player
	if p.VolumeStep != nil && p.VolumeMax != nil && s.Level > *p.VolumeMax {
		s.Level = *p.VolumeMax // the maximum dropped mid-ramp; the player already lowered it
	}
	if m.in.Kind == InputObserve && !m.quiet() && !m.limitMoved() && p.VolumeStep != nil && *p.VolumeStep != s.Level {
		// The child turned the volume: keep it and stop ramping.
		m.run.ChildVolume = true
		m.note("volume_kept", "")
		m.next()
		return
	}
	if s.Pending || s.Outbox != nil || m.now.Before(s.NextAt) {
		return
	}
	target := m.limit(step.Level)
	if s.Level == target {
		m.next()
		return
	}
	if target > s.Level {
		s.Level++
	} else {
		s.Level--
	}
	m.send(Command{Action: "volume_set", Level: s.Level})
	s.NextAt = s.NextAt.Add(rampInterval(step.Seconds, s.From, m.limit(step.Level)))
}
