package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestHistoryClockDoesNotRenewOnTelemetryOrRetainedPackets(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicEvents, `{"cardId":"card","playbackStatus":"playing","chapterKey":"c","trackKey":"t"}`, at)
	equal(t, Project(s, at).PlaybackObservedAt, at.UnixMilli())
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":50}}`, at.Add(time.Second))
	s = receive(t, s, yoto.TopicResponse, `{"status":{"card-play":"OK"}}`, at.Add(2*time.Second))
	equal(t, Project(s, at.Add(2*time.Second)).PlaybackObservedAt, at.UnixMilli())
	p, err := Decode(yoto.TopicEvents, []byte(`{"playbackStatus":"playing"}`))
	if err != nil {
		t.Fatal(err)
	}
	p.Retained = true
	s = Apply(s, p, at.Add(3*time.Second))
	equal(t, Project(s, at.Add(3*time.Second)).PlaybackObservedAt, at.UnixMilli())
	equal(t, Project(s, at.Add(FreshFor)).PlaybackObservedAt, int64(0))
	equal(t, Project(Disconnected(s), at.Add(4*time.Second)).PlaybackObservedAt, int64(0))
}
