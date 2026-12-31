package actor

import (
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestNavigationUsesTheSessionsCurrentCardAtActorDispatch(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicStatus, `{"status":{"batteryLevel":50,"cardInserted":1,"activeCard":"A"}}`, at)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"A","chapterKey":"old","trackKey":"one","playbackStatus":"playing"}`, at)
	view := controlProjection(s, at, "session")
	selection := yoto.CardSelection{CardID: "A", ChapterKey: "next", TrackKey: "first", Revision: strings.Repeat("b", 64)}
	request := ControlRequest{Action: "card_navigate", Revision: view.ControlRevision, Start: &selection}
	if _, err := PlanControl(view, request); err != nil {
		t.Fatal(err)
	}
	// A quiet player keeps its current card for navigation within the session.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":51}}`, at.Add(12*time.Second))
	view = controlProjection(s, at.Add(12*time.Second), "session")
	request.Revision = view.ControlRevision
	if _, err := PlanControl(view, request); err != nil {
		t.Fatal(view, err)
	}
	request.Action = "card_start"
	if _, err := PlanControl(view, request); err != nil {
		t.Fatal("ordinary starts changed", err)
	}
}

func TestNavigationSelectionCannotChangeCurrentCardOrBypassCache(t *testing.T) {
	view := Snapshot{Connection: "online", ControlRevision: strings.Repeat("a", 64), PlaybackControllable: true, CardStartControllable: true, CardID: "A", ChapterKey: "c", TrackKey: "t"}
	selection := yoto.CardSelection{CardID: "B", ChapterKey: "c2", TrackKey: "t2", Revision: strings.Repeat("b", 64)}
	request := ControlRequest{Action: "card_navigate", Revision: view.ControlRevision, Start: &selection}
	if _, err := PlanControl(view, request); !errors.Is(err, ErrControlUnavailable) {
		t.Fatal(err)
	}
	selection.CardID = "A"
	pool := &Pool{opts: PoolOptions{AllowStart: func(yoto.CardSelection) bool { return false }}}
	if _, err := pool.prepareControl(view, &controlMailbox{}, request); !errors.Is(err, ErrControlChanged) {
		t.Fatal(err)
	}
	selection.TrackKey = ""
	if ValidControlRequest(request) {
		t.Fatal("chapter without track accepted")
	}
}
