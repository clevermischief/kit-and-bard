package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestStreamingSinceStartsOnceAndResetsOnTrackChange(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := controlState(t, at)
	state = receive(t, state, yoto.TopicEvents, `{"cardId":"CardA","chapterKey":"c1","trackKey":"t1","playbackStatus":"playing","streaming":false}`, at)
	if Project(state, at).StreamingSince != 0 {
		t.Fatal("not streaming yet")
	}
	started := at.Add(40 * time.Second)
	state = receive(t, state, yoto.TopicEvents, `{"streaming":true}`, started)
	later := started.Add(5 * time.Minute)
	for step := started.Add(5 * time.Second); !step.After(later); step = step.Add(5 * time.Second) {
		state = receive(t, state, yoto.TopicEvents, `{"streaming":true,"chapterKey":"c1","trackKey":"t1"}`, step)
	}
	if got := Project(state, later).StreamingSince; got != started.UnixMilli() {
		t.Fatalf("streaming since = %d, want first report", got)
	}
	changed := receive(t, state, yoto.TopicEvents, `{"chapterKey":"c1","trackKey":"t2"}`, later.Add(time.Second))
	if Project(changed, later.Add(time.Second)).Streaming != nil {
		t.Fatal("new track inherited the previous track's streaming flag")
	}
	state = receive(t, state, yoto.TopicEvents, `{"chapterKey":"c1","trackKey":"t2","streaming":true}`, later.Add(time.Second))
	if got := Project(state, later.Add(time.Second)).StreamingSince; got != later.Add(time.Second).UnixMilli() {
		t.Fatal("track change kept the old start", got)
	}
	state = receive(t, state, yoto.TopicEvents, `{"streaming":false}`, later.Add(2*time.Second))
	if Project(state, later.Add(2*time.Second)).StreamingSince != 0 {
		t.Fatal("stopped stream kept a start time")
	}
	state = receive(t, state, yoto.TopicEvents, `{"streaming":true}`, later.Add(3*time.Second))
	if Project(state, later.Add(3*time.Second+FreshFor)).StreamingSince != 0 {
		t.Fatal("stale streaming report still projected")
	}
}
