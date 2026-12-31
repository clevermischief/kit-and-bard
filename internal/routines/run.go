package routines

import "time"

const (
	// grace is how long after a command a matching change counts as the routine's own,
	// and after a parent's dashboard command as the parent's rather than the child's.
	grace = 10 * time.Second
	// offlineLimit ends a run (other than pauses between tracks) whose player went off.
	offlineLimit = 2 * time.Minute
	startTimeout = 30 * time.Second
	maxRetries   = 5
	maxNotes     = 20
)

// NewRun returns a waiting run. A scheduled run waits up to StartWindow for an asleep
// player; Run now does not wait.
func NewRun(start Start, now time.Time) Run {
	run := Run{RoutineID: start.RoutineID, Name: start.Name, PlayerID: start.PlayerID, Scheduled: start.Scheduled,
		Slot: start.Slot, Depth: start.Depth, Steps: append([]Step(nil), start.Steps...),
		Status: StatusWaiting, Step: -1, StartedAt: now, WaitUntil: now}
	if start.Scheduled {
		deadlineFrom := start.SlotStart
		if deadlineFrom.IsZero() { // Chained routines have no clock slot.
			deadlineFrom = now
		}
		run.WaitUntil = deadlineFrom.Add(StartWindow)
	}
	return run
}

// Supersede ends an active run because another start replaced it.
func Supersede(run Run, now time.Time) Run {
	if run.Status.Active() {
		m := machine{run: run, now: now}
		m.finish(StatusSuperseded, "replaced")
		return m.run
	}
	return run
}

type machine struct {
	run      Run
	in       Input
	now      time.Time
	out      Output
	sent     bool // the pending command was just handed over
	retried  bool // it was not sent; send it again on the next input
	finished bool // next chapter found no chapter to play
}

// Advance applies one input to a run and returns the new run and what to do next.
func Advance(run Run, in Input, now time.Time) (Run, Output) {
	if !run.Status.Active() {
		return run, Output{}
	}
	m := machine{run: run, in: in, now: now}
	m.handle()
	return m.run, m.out
}

func (m *machine) handle() {
	switch m.in.Kind {
	case InputCancel:
		m.finish(StatusCancelled, "cancelled")
		return
	case InputParent:
		m.parent()
		return
	case InputResult:
		if !m.result() {
			return
		}
	}
	m.trackOnline()
	if m.run.Status == StatusWaiting {
		m.wake()
		m.flush()
		return
	}
	if m.in.Kind == InputSkip {
		m.note("skipped", m.run.Steps[m.run.Step].Type)
		m.next()
	} else if !m.overridden() {
		m.runStep()
	}
	m.flush()
	if m.in.Kind == InputObserve {
		m.remember()
	}
}

// parent handles a parent's command from the dashboard: Stop and Pause all cancel the run;
// any other does not count as the child's choice.
func (m *machine) parent() {
	if m.in.Action == "stop" || m.in.Action == "pause_all" {
		m.finish(StatusCancelled, "parent_stopped")
		return
	}
	m.run.ParentUntil = m.now.Add(grace)
}

// result records how the pending command went; false when the run ended.
func (m *machine) result() bool {
	s := &m.run.S
	if !s.Pending {
		return true
	}
	s.Pending = false
	switch m.in.Result.Outcome {
	case ResultRetry:
		s.Retries++
		m.retried = true
		if s.Retries > maxRetries {
			return m.refused()
		}
		return true
	case ResultFailed:
		m.finish(StatusFailed, "command_failed")
		return false
	case ResultFinished:
		m.finished = true
	}
	s.Outbox, s.Retries, m.sent = nil, 0, true
	m.run.OursUntil = m.now.Add(grace)
	return true
}

// refused handles a command the player kept turning down. A pause between tracks goes back
// to waiting for listening, with the start grace again (a player on but idle has nothing to
// pause); anything else fails the run.
func (m *machine) refused() bool {
	s := &m.run.S
	if m.currentType() != StepPauses || s.Outbox == nil || s.Outbox.Action != "pause" {
		m.finish(StatusFailed, "command_rejected")
		return false
	}
	m.note("pause_refused", "")
	used := max(s.Used-1, 0)
	*s = StepState{Used: used, Phase: "await_card", Deadline: m.now.Add(startGrace)}
	return true
}

func (m *machine) trackOnline() {
	if m.in.Kind != InputObserve {
		return
	}
	if m.in.Player.Online {
		m.run.OfflineSince = time.Time{}
	} else if m.run.OfflineSince.IsZero() {
		m.run.OfflineSince = m.now
	}
}

// wake starts a waiting run once its player is on, or skips it when the wait is over.
func (m *machine) wake() {
	// An online observation can arrive before the expiry tick at the same instant.
	if !m.now.Before(m.run.WaitUntil) && (m.run.Scheduled || !m.in.Player.Online) {
		m.finish(StatusSkipped, "player_off")
		return
	}
	if !m.in.Player.Online {
		return
	}
	m.run.Status, m.run.WaitUntil = StatusRunning, time.Time{}
	m.remember()
	m.next()
}

// overridden applies the child's choice: a card put in, an alarm or a pause on the
// player ends the run; a volume set on the player is kept. Pauses between tracks watch the
// player themselves.
func (m *machine) overridden() bool {
	if m.run.Status != StatusRunning || m.currentType() == StepPauses {
		return false
	}
	if !m.run.OfflineSince.IsZero() && !m.now.Before(m.run.OfflineSince.Add(offlineLimit)) {
		m.finish(StatusYielded, "player_off")
		return true
	}
	if m.in.Kind != InputObserve || !m.run.Seen.Known || !m.in.Player.Online {
		return false
	}
	if m.childChoice() {
		return true
	}
	m.childVolume()
	return false
}

func (m *machine) quiet() bool {
	return m.now.Before(m.run.OursUntil) || m.now.Before(m.run.ParentUntil)
}

// childChoice ends the run when the child put a card in, an alarm went off or the
// child paused on the player.
func (m *machine) childChoice() bool {
	p, seen := m.in.Player, m.run.Seen
	switch {
	case p.Presence == "physical" && p.CardID != "" && (seen.Presence != "physical" || seen.CardID != p.CardID):
		m.finish(StatusYielded, "card_inserted")
		return true
	case p.Presence == "alarm" && seen.Presence != "alarm":
		m.finish(StatusYielded, "alarm")
		return true
	case p.Playback == "paused" && seen.Playback == "playing" && !m.quiet():
		m.finish(StatusYielded, "paused_on_player")
		return true
	}
	return false
}

// childVolume keeps a volume the child set: later volume steps pass over. A sleep timer
// fades the volume itself, so changes while one runs do not count.
func (m *machine) childVolume() {
	p, seen := m.in.Player, m.run.Seen
	if m.run.ChildVolume || m.quiet() || p.SleepActive || p.VolumeStep == nil || seen.Volume == nil {
		return
	}
	if *p.VolumeStep != *seen.Volume && !m.limitMoved() {
		m.run.ChildVolume = true
		m.note("volume_kept", "")
	}
}

func (m *machine) remember() {
	p := m.in.Player
	if !p.Online {
		return
	}
	m.run.Seen = Seen{Known: true, CardID: p.CardID, Presence: p.Presence, Playback: p.Playback, Volume: p.VolumeStep, Max: p.VolumeMax}
}

// flush hands the step's command to the runtime once the player is on and nothing is pending.
func (m *machine) flush() {
	s := &m.run.S
	if m.run.Status != StatusRunning || s.Outbox == nil || s.Pending || m.retried || !m.in.Player.Online {
		return
	}
	command := *s.Outbox
	m.out.Command, s.Pending = &command, true
	m.run.OursUntil = m.now.Add(grace)
}

func (m *machine) send(c Command) { m.run.S.Outbox = &c }

func (m *machine) currentType() string {
	if m.run.Step < 0 || m.run.Step >= len(m.run.Steps) {
		return ""
	}
	return m.run.Steps[m.run.Step].Type
}

// next moves to the following step, passing over steps that finish at once.
func (m *machine) next() {
	for m.run.Status == StatusRunning {
		m.run.Step++
		m.run.S = StepState{}
		if m.run.Step >= len(m.run.Steps) {
			m.finish(StatusDone, "")
			return
		}
		if !m.begin(m.run.Steps[m.run.Step]) {
			return
		}
	}
}

func (m *machine) finish(status Status, detail string) {
	m.run.Status, m.run.Detail, m.run.EndedAt = status, detail, m.now
	m.run.S.Outbox, m.run.S.Pending = nil, false
}

func (m *machine) note(code, value string) {
	m.run.Notes = append(m.run.Notes, Note{Code: code, Value: value, At: m.now.UnixMilli()})
	if len(m.run.Notes) > maxNotes {
		m.run.Notes = m.run.Notes[len(m.run.Notes)-maxNotes:]
	}
}

// NextWake is when the run next needs a tick; zero when only player reports move it.
func NextWake(run Run) time.Time {
	if !run.Status.Active() {
		return time.Time{}
	}
	var wake time.Time
	earliest := func(t time.Time) {
		if !t.IsZero() && (wake.IsZero() || t.Before(wake)) {
			wake = t
		}
	}
	if run.Status == StatusWaiting {
		return run.WaitUntil
	}
	if !run.OfflineSince.IsZero() && run.Steps[run.Step].Type != StepPauses {
		earliest(run.OfflineSince.Add(offlineLimit))
	}
	earliest(run.S.Deadline)
	earliest(run.S.IdleUntil)
	earliest(run.S.NextAt)
	return wake
}

// Resume continues a run loaded after a restart. A run saved StartWindow or more
// before now ends as interrupted. A command that was in flight is sent again only when
// repeating it is harmless; a card start or pause is taken as possibly sent.
func Resume(run Run, savedAt, now time.Time) (Run, Output) {
	if !run.Status.Active() {
		return run, Output{}
	}
	if !now.Before(savedAt.Add(StartWindow)) {
		m := machine{run: run, now: now}
		m.finish(StatusInterrupted, "restarted")
		return m.run, Output{}
	}
	// Seen is kept: a card put in while the server was down still ends the run.
	run.OursUntil, run.ParentUntil = time.Time{}, time.Time{}
	if run.S.Pending && run.S.Outbox != nil && run.S.Outbox.idempotent() {
		run.S.Pending = false
		return run, Output{}
	}
	if run.S.Pending {
		return Advance(run, Input{Kind: InputResult, Result: Result{Outcome: ResultUncertain}}, now)
	}
	return run, Output{}
}
