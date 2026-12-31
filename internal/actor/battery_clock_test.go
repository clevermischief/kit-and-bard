package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestBatteryClocksDoNotFollowRedrawsAcksOrUnrelatedFields(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "p"}), yoto.TopicStatus, `{"status":{"batteryLevel":0,"charging":0,"userVolume":0}}`, at)
	s = receive(t, s, yoto.TopicResponse, `{"status":{"card-play":"OK"}}`, at.Add(time.Second))
	v := Project(s, at.Add(time.Second))
	if v.BatteryObservedAt != at.UnixMilli() || v.ChargingObservedAt != at.UnixMilli() || v.VolumeObservedAt != at.UnixMilli() {
		t.Fatal(v)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"userVolume":25}}`, at.Add(2*time.Second))
	v = Project(s, at.Add(2*time.Second))
	if v.BatteryObservedAt != at.UnixMilli() || v.ChargingObservedAt != at.UnixMilli() || v.VolumeObservedAt != at.Add(2*time.Second).UnixMilli() {
		t.Fatal(v)
	}
	packet, err := Decode(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":99,"charging":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	packet.Retained = true
	s = Apply(s, packet, at.Add(3*time.Second))
	if Project(s, at.Add(3*time.Second)).BatteryObservedAt != at.UnixMilli() {
		t.Fatal("retained telemetry renewed clock")
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":101,"charging":2}}`, at.Add(4*time.Second))
	v = Project(s, at.Add(4*time.Second))
	if v.Battery != nil || v.BatteryObservedAt != 0 || v.Charging != nil || v.ChargingObservedAt != 0 {
		t.Fatal("invalid became zero", v)
	}
	if v = Project(s, at.Add(3*time.Minute)); v.VolumeObservedAt != 0 {
		t.Fatal("expired volume retained a fresh clock")
	}
}
