package actor

import (
	"time"

	"kitandbard/internal/yoto"
)

// applySleep merges the timer from one events message. Players report
// sleepTimerActive only when it changes but sleepTimerSeconds every few seconds
// while a timer runs (a v3 reports active once, then seconds every 6 s),
// so a time left with no flag beside it also says the timer is still on. Without
// that, the flag aged out after FreshFor and the countdown's start went stale.
func applySleep(state State, update yoto.Events, at time.Time) State {
	if update.SleepTimerActive != nil {
		if !*update.SleepTimerActive || !fresh(state.sleepActive, at) || !state.sleepActive.value {
			state.sleepSeconds = reading[int64]{}
		}
		set(&state.sleepActive, *update.SleepTimerActive, at)
	}
	if update.SleepTimerLeft != nil {
		state.sleepSeconds = reading[int64]{}
		left := *update.SleepTimerLeft
		if left < 0 || left > 43200 {
			return state
		}
		if update.SleepTimerActive == nil && left > 0 {
			set(&state.sleepActive, true, at)
		}
		if state.sleepActive.at.IsZero() || state.sleepActive.value {
			set(&state.sleepSeconds, int64(left), at)
		}
	}
	return state
}

func projectSleep(state State, now time.Time, view Snapshot) Snapshot {
	view.SleepTimerActive = current(state.sleepActive, now)
	if view.SleepTimerActive == nil {
		return view
	}
	view.SleepTimerObservedAt = state.sleepActive.at.UnixMilli()
	if *view.SleepTimerActive {
		view.SleepTimerSeconds = current(state.sleepSeconds, now)
		if view.SleepTimerSeconds == nil {
			view.SleepTimerObservedAt = 0
		} else {
			view.SleepTimerObservedAt = min(view.SleepTimerObservedAt, state.sleepSeconds.at.UnixMilli())
		}
	}
	return view
}
