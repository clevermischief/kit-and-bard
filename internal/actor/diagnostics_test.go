package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestDiagnosticsReceiptsDoNotRenewMeaningfulState(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicEvents, `{"volume":4}`, now)
	first := Project(s, now)
	if first.LastMessageAt != now.UnixMilli() || first.LastUpdateAt != now.UnixMilli() {
		t.Fatal("missing initial clocks")
	}
	s = receive(t, s, yoto.TopicResponse, `{"status":{"card-play":"OK"}}`, now.Add(time.Minute))
	view := Project(s, now.Add(time.Minute))
	if view.LastMessageAt != now.Add(time.Minute).UnixMilli() || view.LastUpdateAt != first.LastUpdateAt {
		t.Fatal("ACK renewed data clock")
	}
	packet, err := Decode(yoto.TopicEvents, []byte(`{"volume":8}`))
	if err != nil {
		t.Fatal(err)
	}
	packet.Retained = true
	view = Project(Apply(s, packet, now.Add(2*time.Minute)), now.Add(2*time.Minute))
	if view.LastMessageAt != now.Add(time.Minute).UnixMilli() || view.LastUpdateAt != first.LastUpdateAt {
		t.Fatal("retained packet renewed diagnostics")
	}
	view = Project(Disconnected(s), now.Add(time.Hour))
	if view.LastMessageAt != now.Add(time.Minute).UnixMilli() || view.LastUpdateAt != first.LastUpdateAt || view.MQTTSession != "disconnected" {
		t.Fatal("disconnect lost historical clocks")
	}
	view = Project(New(Identity{ID: "p"}), now.Add(time.Hour))
	if view.LastMessageAt != 0 || view.LastUpdateAt != 0 {
		t.Fatal("new runtime manufactured receipt evidence")
	}
}
