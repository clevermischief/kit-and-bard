package notify

import (
	"net/http"
	"testing"
	"time"
)

func TestStreamDownAlertsOncePerRoutineAndCard(t *testing.T) {
	now := &clock{now: at(19, 30)}
	s, _ := newService(t, &http.Client{}, now)
	s.StreamDown("Bedtime", "Night Radio")
	s.StreamDown("Bedtime", "Night Radio") // the same routine on a second player
	s.StreamDown("Nap", "")
	first, second := <-s.queue, <-s.queue
	if first.Event != EventRoutineStream || first.Priority != 4 || first.Title != "Stream not answering" ||
		first.Body != "Bedtime: Night Radio did not answer when the routine started it. It was played anyway; check the stream in the card's details." {
		t.Fatalf("alert %+v", first)
	}
	if second.Body[:len("Nap: a stream card ")] != "Nap: a stream card " || second.Key == first.Key {
		t.Fatalf("untitled alert %+v", second)
	}
	if len(s.queue) != 0 {
		t.Fatal("repeated within the hour")
	}
	now.Set(at(19, 30).Add(streamRepeat + time.Minute))
	s.StreamDown("Bedtime", "Night Radio")
	if len(s.queue) != 1 {
		t.Fatal("not alerted again after the hour")
	}
}

func TestStreamAlertsAreSubscribable(t *testing.T) {
	in := Input{Kind: KindNtfy, Name: "Phone", Enabled: true, Events: []string{EventRoutineStream}, URL: "https://ntfy.example/kb"}
	if err := in.validate(true); err != nil {
		t.Fatal(err)
	}
	if tag(EventRoutineStream) != "warning" {
		t.Fatal("tag")
	}
}
