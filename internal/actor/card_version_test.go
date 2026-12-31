package actor

import (
	"strings"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestCardVersionHintsStayWithTheirCardAndDoNotRefreshEvidence(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := New(Identity{ID: "invented"})
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1}}`, at)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","cardUpdatedAt":"v1"}`, at.Add(time.Second))
	view := Project(s, at.Add(time.Second))
	if view.CardVersion != "v1" || view.LastCardVersion != "v1" {
		t.Fatal("version hint not projected")
	}
	s = receive(t, s, yoto.TopicEvents, `{"cardUpdatedAt":"ambiguous"}`, at.Add(2*time.Second))
	if Project(s, at.Add(2*time.Second)).CardVersion != "v1" {
		t.Fatal("keyless metadata was attributed to current card")
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"AlarmA","cardInserted":4}}`, at.Add(3*time.Second))
	view = Project(s, at.Add(3*time.Second))
	if view.CardVersion != "" || view.LastCardID != "CardA" || view.LastCardVersion != "v1" {
		t.Fatal("alarm corrupted family card metadata")
	}
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardB","cardUpdatedAt":"v2"}`, at.Add(4*time.Second))
	view = Project(s, at.Add(FreshFor+5*time.Second))
	if view.Connection != "offline" || view.CardID != "" || view.LastCardVersion != "v1" {
		t.Fatal("metadata hints renewed playback evidence")
	}
	if _, err := Decode(yoto.TopicEvents, []byte(`{"cardId":"CardA","cardUpdatedAt":"`+strings.Repeat("x", 129)+`"}`)); err == nil {
		t.Fatal("unbounded metadata hint accepted")
	}
}
