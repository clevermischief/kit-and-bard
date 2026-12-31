package actor

import (
	"encoding/json"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestBookmarkStartPreservesExactSecondsAndZero(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicStatus, `{"status":{"batteryLevel":50,"cardInserted":0}}`, at)
	view := controlProjection(s, at, "session")
	for _, seconds := range []int{0, 123} {
		request := ControlRequest{Action: "card_start", Revision: view.ControlRevision, Start: &yoto.CardSelection{CardID: "A", ChapterKey: "c", TrackKey: "t", Revision: "0123456789012345678901234567890123456789012345678901234567890123", SecondsIn: &seconds}}
		command, err := PlanControl(view, request)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := command.Payload()
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			SecondsIn *int   `json:"secondsIn"`
			Chapter   string `json:"chapterKey"`
			Track     string `json:"trackKey"`
		}
		if err := json.Unmarshal(payload, &body); err != nil {
			t.Fatal(err)
		}
		if body.SecondsIn == nil || *body.SecondsIn != seconds || body.Chapter != "c" || body.Track != "t" {
			t.Fatal(string(payload))
		}
		request.Start.TrackKey = ""
		if ValidControlRequest(request) {
			t.Fatal("position without track admitted")
		}
	}
}

func TestPositionClockDoesNotRenewOnTelemetryOrRetainedReports(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicEvents, `{"cardId":"A","chapterKey":"c","trackKey":"t","position":30,"playbackStatus":"playing"}`, at)
	equal(t, Project(s, at).PositionObservedAt, at.UnixMilli())
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":70}}`, at.Add(time.Second))
	equal(t, Project(s, at.Add(time.Second)).PositionObservedAt, at.UnixMilli())
	p, err := Decode(yoto.TopicEvents, []byte(`{"position":999}`))
	if err != nil {
		t.Fatal(err)
	}
	p.Retained = true
	s = Apply(s, p, at.Add(2*time.Second))
	equal(t, Project(s, at.Add(2*time.Second)).PositionObservedAt, at.UnixMilli())
	s = receive(t, s, yoto.TopicEvents, `{"chapterKey":"next","trackKey":"next"}`, at.Add(3*time.Second))
	equal(t, Project(s, at.Add(3*time.Second)).PositionObservedAt, int64(0))
}
