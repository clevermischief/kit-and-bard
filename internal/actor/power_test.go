package actor

import (
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestPowerComesFromStatusAndLastsLikeTheBattery(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "invented"}), yoto.TopicStatus,
		`{"status":{"batteryLevel":80,"headphones":0,"bluetoothHp":1,"nightlightMode":"off","dayBright":100,"nightBright":40,"dbatTimeout":60,"shutdownTimeout":3600}}`, at)
	v := Project(s, at)
	if v.Power == nil || v.PowerObservedAt != at.UnixMilli() {
		t.Fatalf("power not read: %+v", v.Power)
	}
	want := Power{Headphones: ptr(false), Bluetooth: ptr(true), Nightlight: ptr(false), DayBright: ptr(int64(100)), NightBright: ptr(int64(40)), DimTimeout: ptr(int64(60)), Shutdown: ptr(int64(3600))}
	if !reflect.DeepEqual(*v.Power, want) {
		t.Fatalf("power %+v", v.Power)
	}
	// A mini has no night light: the field is absent and stays unknown. Bad values are dropped.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"headphones":1,"bluetoothHp":7,"dayBright":-3}}`, at.Add(5*time.Minute))
	p := Project(s, at.Add(5*time.Minute)).Power
	if p == nil || !*p.Headphones || p.Bluetooth != nil || p.Nightlight != nil || p.DayBright != nil {
		t.Fatalf("second reply %+v", p)
	}
	if Project(s, at.Add(5*time.Minute+BatteryFreshFor)).Power != nil {
		t.Fatal("power older than BatteryFreshFor was kept")
	}
	// Any mode other than "off" is a lit night light.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"nightlightMode":"on"}}`, at.Add(6*time.Minute))
	if p := Project(s, at.Add(6*time.Minute)).Power; p == nil || p.Nightlight == nil || !*p.Nightlight {
		t.Fatalf("night light %+v", p)
	}
}

func TestEarlierHeadphoneReportCannotReturnOnWake(t *testing.T) {
	at := time.Unix(1800000000, 0)
	start := receive(t, New(Identity{ID: "example"}), yoto.TopicStatus, `{"status":{"headphones":1,"bluetoothHp":1}}`, at)
	for _, tc := range []struct {
		state State
		at    time.Time
		topic yoto.Topic
		body  string
	}{
		{Disconnected(start), at.Add(time.Second), yoto.TopicEvents, `{"playbackStatus":"playing"}`},
		{start, at.Add(FreshFor), yoto.TopicEvents, `{"playbackStatus":"playing"}`},
		{start, at.Add(time.Second), yoto.TopicStatus, `{"status":{"batteryLevel":90}}`},
	} {
		v := Project(receive(t, tc.state, tc.topic, tc.body, tc.at), tc.at)
		if v.Power != nil && (v.Power.Headphones != nil || v.Power.Bluetooth != nil) {
			t.Fatal("revived a previous headphone report")
		}
	}
}
