package routines

import "time"

// begin starts a step; true when it finished at once.
func (m *machine) begin(step Step) bool {
	p := m.in.Player
	switch step.Type {
	case StepVolume:
		return m.beginVolume(step)
	case StepRamp:
		return m.beginRamp(step)
	case StepLight:
		// Only the full-size v3 player has a night light; Minis answer FAIL.
		if p.Model != "v3" {
			m.note("light_skipped", "")
			return true
		}
		m.sendPhase(Command{Action: "night_light", Colour: step.Colour})
	case StepSleep:
		// A shorter timer already running (the child's, or a stream limit) is kept.
		if p.SleepActive && p.SleepSeconds > 0 && p.SleepSeconds <= int64(step.Seconds) {
			m.note("sleep_kept", "")
			return true
		}
		m.sendPhase(Command{Action: "sleep_timer", Seconds: step.Seconds})
	case StepStop:
		if p.Playback == "stopped" {
			return true
		}
		m.sendPhase(Command{Action: "stop"})
	case StepWait:
		m.run.S.Phase, m.run.S.Deadline = "wait", m.now.Add(time.Duration(step.Seconds)*time.Second)
	case StepRoutine:
		m.chain(step)
	case StepPlay, StepNext:
		m.beginPlay(step)
	case StepPauses:
		return m.beginPauses(step)
	}
	return false
}

func (m *machine) sendPhase(c Command) {
	m.run.S.Phase = "send"
	m.send(c)
}

func (m *machine) chain(step Step) {
	if m.run.Depth+1 > MaxChain {
		m.finish(StatusFailed, "chain_limit")
		return
	}
	m.out.Chain = step.RoutineID
	m.finish(StatusDone, "chained")
}

// runStep moves the current step on after an input.
func (m *machine) runStep() {
	if m.run.Status != StatusRunning {
		return
	}
	step := m.run.Steps[m.run.Step]
	switch {
	case step.Type == StepPlay || step.Type == StepNext:
		m.runPlay(step)
	case step.Type == StepPauses:
		m.runPauses(step)
	case m.run.S.Phase == "ramp":
		m.runRamp(step)
	case m.run.S.Phase == "wait":
		if !m.now.Before(m.run.S.Deadline) {
			m.next()
		}
	case m.run.S.Phase == "send" && m.sent:
		m.next()
	}
}
