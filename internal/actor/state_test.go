package actor

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func ptr[T any](v T) *T { return &v }

func receive(t *testing.T, s State, topic yoto.Topic, payload string, at time.Time) State {
	t.Helper()
	p, err := Decode(topic, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return Apply(s, p, at)
}

func TestProjectionPreservesUnknownAndZeroAndUsesUserVolume(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := New(Identity{ID: "dev-test", Name: "Test"})
	if v := Project(s, at); v.Connection != "unknown" || v.Battery != nil || v.ObservedAt != 0 {
		t.Fatal(v)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"productType":"minie","batteryLevel":0,"charging":0,"userVolume":0,"volume":99}}`, at)
	v := Project(s, at)
	equal(t, v.Battery, ptr(int64(0)))
	equal(t, v.Volume, ptr(int64(0)))
	equal(t, v.Charging, ptr(false))
	equal(t, v.Player.Model, "minie")
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":54}}`, at.Add(time.Second))
	v = Project(s, at.Add(time.Second))
	if *v.Battery != 54 || *v.Volume != 0 || *v.Charging {
		t.Fatal("partial status erased readings")
	}
	s = receive(t, s, yoto.TopicEvents, `{"volume":8,"volumeMax":8}`, at.Add(2*time.Second))
	if v = Project(s, at.Add(2*time.Second)); *v.Volume != 50 {
		t.Fatal("volumeMax incorrectly became the denominator")
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":101,"charging":2,"userVolume":-1}}`, at.Add(3*time.Second))
	v = Project(s, at.Add(3*time.Second))
	if v.Battery != nil || v.Volume != nil || v.Charging != nil {
		t.Fatal("invalid readings did not become unknown")
	}
}

func TestCardAndTrackTransitionsNeverMixPreviousMetadata(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"a","cardInserted":1,"playingStatus":5}}`, at)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"a","chapterKey":"c1","chapterTitle":"Old chapter","trackKey":"t1","trackTitle":"Old track","position":29,"trackLength":100}`, at)
	s = receive(t, s, yoto.TopicEvents, `{"chapterKey":"c2","trackKey":"t2","trackTitle":"New track"}`, at.Add(time.Second))
	v := Project(s, at.Add(time.Second))
	equal(t, v.ChapterTitle, "")
	equal(t, v.TrackTitle, "New track")
	equal(t, v.Position, (*int64)(nil))
	equal(t, v.Duration, (*int64)(nil))
	s = receive(t, s, yoto.TopicEvents, `{"chapterTitle":"New chapter","trackLength":200,"position":0}`, at.Add(2*time.Second))
	v = Project(s, at.Add(2*time.Second))
	if v.TrackTitle != "New track" || v.ChapterTitle != "New chapter" || *v.Duration != 200 || *v.Position != 0 {
		t.Fatal("split update was not merged", v)
	}
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"b","source":"card"}`, at.Add(3*time.Second))
	v = Project(s, at.Add(3*time.Second))
	if v.CardID != "b" || v.LastCardID != "a" {
		t.Fatal("new card not recorded", v)
	}
	if v.TrackTitle != "" || v.CardPresence != "unknown" || v.Playback != "unknown" {
		t.Fatal("new card inherited old evidence", v)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0}}`, at.Add(4*time.Second))
	v = Project(s, at.Add(4*time.Second))
	if v.CardID != "" || v.LastCardID != "a" || v.CardPresence == "physical" {
		t.Fatal("historical card lost or presented as current", v)
	}
}

func TestPresenceAndPlaybackEnumsRemainConservative(t *testing.T) {
	at := time.Unix(1800000000, 0)
	for _, tc := range []struct{ raw, presence, playback string }{
		{`{"status":{"activeCard":"a","cardInserted":1,"playingStatus":5}}`, "physical", "playing"},
		{`{"status":{"activeCard":"a","cardInserted":2,"playingStatus":0}}`, "remote", "unknown"},
		{`{"status":{"activeCard":"a","cardInserted":4,"playingStatus":5}}`, "alarm", "playing"},
		{`{"status":{"activeCard":"a","cardInserted":88,"playingStatus":2}}`, "unknown", "unknown"},
	} {
		s := receive(t, New(Identity{}), yoto.TopicStatus, tc.raw, at)
		v := Project(s, at)
		if v.CardPresence != tc.presence || v.Playback != tc.playback {
			t.Fatal(v)
		}
	}
	s := receive(t, New(Identity{}), yoto.TopicEvents, `{"cardId":"a","source":"card","playbackStatus":"paused"}`, at)
	if v := Project(s, at); v.CardPresence != "unknown" || v.Playback != "paused" {
		t.Fatal(v)
	}
}

// Battery and charging change slowly and are only reported on request, so they
// outlast the other readings, for BatteryFreshFor.
func TestBatteryOutlastsOtherReadings(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"a","cardInserted":1,"batteryLevel":50,"charging":1}}`, at)
	if v := Project(s, at.Add(FreshFor)); v.Battery == nil || *v.Battery != 50 || v.Charging == nil || v.CardID != "" {
		t.Fatal(v)
	}
	if v := Project(s, at.Add(BatteryFreshFor)); v.Battery != nil || v.Charging != nil {
		t.Fatal("battery outlived its window", v)
	}
}

func TestFreshnessIsPerReadingAndAcknowledgementsCannotReviveState(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"a","cardInserted":1,"playingStatus":5,"batteryLevel":50,"userVolume":25}}`, at)
	if v := Project(s, at.Add(FreshFor-time.Nanosecond)); v.Connection != "online" || v.Battery == nil {
		t.Fatal(v)
	}
	if v := Project(s, at.Add(FreshFor)); v.Connection != "offline" || v.CardID != "" || v.LastCardID != "a" {
		t.Fatal(v)
	}
	s = receive(t, s, yoto.TopicResponse, `{"status":{"card-play":"OK","req_body":"private-echo"}}`, at.Add(FreshFor))
	v := Project(s, at.Add(FreshFor))
	if v.Connection != "online" || v.CardPresence != "unknown" || v.Playback != "unknown" || v.Battery == nil || *v.Battery != 50 || v.ObservedAt != at.UnixMilli() {
		t.Fatal("ACK revived readings", v)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":60}}`, at.Add(FreshFor+time.Second))
	v = Project(s, at.Add(FreshFor+time.Second))
	if *v.Battery != 60 || v.CardID != "" || v.Volume != nil {
		t.Fatal("battery update revived unrelated readings", v)
	}
}

func TestReceiptOrderRetainedPacketsAndClockSkew(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicEvents, `{"cardId":"new","volume":8,"eventUtc":1}`, at)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"old","volume":0,"eventUtc":9999999999}`, at.Add(-time.Second))
	v := Project(s, at)
	if v.CardID != "new" || *v.Volume != 50 || v.ObservedAt != at.UnixMilli() {
		t.Fatal("player clock or old receipt overwrote state", v)
	}
	p, err := Decode(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	p.Retained = true
	s = Apply(s, p, at.Add(time.Hour))
	if v = Project(s, at.Add(time.Hour)); v.Connection != "offline" || v.Battery != nil {
		t.Fatal("retained data promoted online", v)
	}
	if v = Project(s, at.Add(-time.Second)); v.Connection != "unknown" || v.CardID != "" || v.Playback != "unknown" {
		t.Fatal("clock rollback promoted presence", v)
	}
	if v = Project(Apply(New(Identity{}), Packet{}, at), at); v.Connection != "unknown" {
		t.Fatal("zero packet promoted online")
	}
}

func TestDecodeRejectsInvalidPacketsWithoutPayloadDisclosure(t *testing.T) {
	for _, tc := range []struct {
		topic   yoto.Topic
		payload string
	}{
		{yoto.TopicStatus, `{"batteryLevel":0}`}, {yoto.TopicStatus, `{"status":null}`},
		{yoto.TopicEvents, `null`}, {yoto.TopicEvents, `[]`},
		{yoto.TopicEvents, `{"volume":"private-secret"}`}, {yoto.TopicResponse, `{"status":false}`},
		{"unknown", `{}`}, {yoto.TopicEvents, strings.Repeat("x", 65537)},
		{yoto.TopicEvents, `{"trackTitle":"` + strings.Repeat("x", 513) + `"}`},
	} {
		if _, err := Decode(tc.topic, []byte(tc.payload)); err == nil || err.Error() != "invalid player packet" {
			t.Fatal("invalid data accepted or disclosed", err)
		}
	}
}

func TestSnapshotAndPacketCannotMutatePriorState(t *testing.T) {
	at := time.Unix(1800000000, 0)
	p, err := Decode(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":50}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := Apply(New(Identity{}), p, at)
	*p.status.Battery = 0
	v := Project(s, at)
	if *v.Battery != 50 {
		t.Fatal("packet alias retained")
	}
	*v.Battery = 100
	if *Project(s, at).Battery != 50 {
		t.Fatal("snapshot mutated state")
	}
}

func TestAlarmDoesNotReplaceKnownCardHistoryAndUnanchoredTrackIsHidden(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"story","cardInserted":1}}`, at)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"tone","cardInserted":4,"playingStatus":5}}`, at.Add(time.Second))
	v := Project(s, at.Add(time.Second))
	equal(t, v.LastCardID, "story")
	equal(t, v.CardPresence, "alarm")
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"new","trackTitle":"Unanchored title","position":50,"trackLength":100}`, at.Add(2*time.Second))
	v = Project(s, at.Add(2*time.Second))
	equal(t, v.TrackTitle, "")
	equal(t, v.Position, (*int64)(nil))
	equal(t, v.Duration, (*int64)(nil))
	equal(t, v.LastCardID, "story")
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0}}`, at.Add(3*time.Second))
	equal(t, Project(s, at.Add(3*time.Second)).LastCardID, "story")
}

func TestFirmwareVersionFlowsFromStatusAndIsBounded(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{ID: "dev-1", Name: "Nursery"}), yoto.TopicStatus, `{"status":{"productType":"v3","fwVersion":"2.26.4"}}`, at)
	v := Project(s, at)
	equal(t, v.Player.Model, "v3")
	equal(t, v.Player.Firmware, "2.26.4")
	if _, err := Decode(yoto.TopicStatus, []byte(`{"status":{"fwVersion":"`+strings.Repeat("9", 513)+`"}}`)); err == nil {
		t.Fatal("oversized fwVersion accepted")
	}
}
