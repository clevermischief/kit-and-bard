package actor

import (
	"fmt"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestSleepReportsMergeAndExpireIndependently(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := controlState(t, at)
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":true,"sleepTimerSeconds":899}`, at)
	view := Project(state, at)
	if view.SleepTimerActive == nil || !*view.SleepTimerActive || *view.SleepTimerSeconds != 899 || view.SleepTimerObservedAt != at.UnixMilli() {
		t.Fatal("timer-only report was lost")
	}
	state = receive(t, state, yoto.TopicEvents, `{"volume":8}`, at.Add(time.Second))
	if *Project(state, at.Add(time.Second)).SleepTimerSeconds != 899 {
		t.Fatal("partial event cleared timer")
	}
	state = receive(t, state, yoto.TopicResponse, `{"status":{"sleep":"OK"}}`, at.Add(FreshFor))
	view = Project(state, at.Add(FreshFor))
	if view.SleepTimerActive != nil || view.SleepTimerSeconds != nil || view.SleepTimerObservedAt != 0 {
		t.Fatal("ACK revived expired timer")
	}
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":true}`, at.Add(FreshFor+time.Second))
	if Project(state, at.Add(FreshFor+time.Second)).SleepTimerSeconds != nil {
		t.Fatal("new active flag revived old remaining time")
	}
}

func TestSleepCancellationContradictionsAndDisconnect(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := controlState(t, at)
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":true,"sleepTimerSeconds":900}`, at)
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":false,"sleepTimerSeconds":899}`, at.Add(time.Second))
	view := Project(state, at.Add(time.Second))
	if view.SleepTimerActive == nil || *view.SleepTimerActive || view.SleepTimerSeconds != nil {
		t.Fatal("inactive timer retained a countdown")
	}
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":true,"sleepTimerSeconds":-1}`, at.Add(2*time.Second))
	if Project(state, at.Add(2*time.Second)).SleepTimerSeconds != nil {
		t.Fatal("invalid countdown accepted")
	}
	state = Disconnected(state)
	state = receive(t, state, yoto.TopicResponse, `{"status":{"sleep":"OK"}}`, at.Add(3*time.Second))
	if Project(state, at.Add(3*time.Second)).SleepTimerActive != nil {
		t.Fatal("reconnect ACK restored timer")
	}
}

func TestTimeLeftKeepsTheTimerOnAndDated(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := controlState(t, at)
	// As a v3 reports it: the flag once, then only the time left every 6 s.
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":true,"sleepTimerSeconds":356}`, at)
	later := at
	for left := 350; left >= 320; left -= 6 {
		later = later.Add(6 * time.Second)
		state = receive(t, state, yoto.TopicEvents, fmt.Sprintf(`{"sleepTimerSeconds":%d}`, left), later)
	}
	later = later.Add(FreshFor - time.Second)
	for left := 200; left >= 180; left -= 6 {
		later = later.Add(6 * time.Second)
		state = receive(t, state, yoto.TopicEvents, fmt.Sprintf(`{"sleepTimerSeconds":%d}`, left), later)
	}
	view := Project(state, later)
	if view.SleepTimerActive == nil || !*view.SleepTimerActive || view.SleepTimerSeconds == nil || *view.SleepTimerSeconds != 182 {
		t.Fatalf("timer lost after the flag aged: %+v", view)
	}
	if view.SleepTimerObservedAt != later.UnixMilli() {
		t.Fatalf("countdown dated %d, want the latest report %d", view.SleepTimerObservedAt, later.UnixMilli())
	}
}

func TestTimeLeftStartsATimerAfterItWasOff(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := controlState(t, at)
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerActive":false}`, at)
	state = receive(t, state, yoto.TopicEvents, `{"sleepTimerSeconds":898}`, at.Add(2*time.Second))
	view := Project(state, at.Add(2*time.Second))
	if view.SleepTimerActive == nil || !*view.SleepTimerActive || view.SleepTimerSeconds == nil || *view.SleepTimerSeconds != 898 {
		t.Fatalf("a new timer's time left was dropped: %+v", view)
	}
}
