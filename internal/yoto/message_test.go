package yoto

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func loadFixture(t *testing.T) []Capture {
	t.Helper()
	f, err := os.Open("testdata/mqtt-messages.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	caps, err := ReadCaptures(f)
	if err != nil {
		t.Fatal(err)
	}
	return caps
}

// strictDecode fails on any field the type does not declare, so a field the player sends but
// we have not modelled shows up here instead of being dropped silently.
func strictDecode(t *testing.T, raw []byte, v any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("strict decode %s: %v", raw, err)
	}
}

func TestReplayFixtureDecodes(t *testing.T) {
	caps := loadFixture(t)
	counts := map[Topic]int{}
	for _, c := range caps {
		counts[c.Kind]++
		switch c.Kind {
		case TopicStatus:
			var wrap struct{ Status Status }
			strictDecode(t, c.Payload, &wrap)
			if _, err := DecodeStatus(c.Payload); err != nil {
				t.Fatal(err)
			}
		case TopicEvents:
			var ev Events
			strictDecode(t, c.Payload, &ev)
		case TopicResponse:
			r, err := DecodeResponse(c.Payload)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Acks) == 0 {
				t.Errorf("response without acknowledgement: %s", c.Payload)
			}
		default:
			t.Errorf("unexpected kind %q", c.Kind)
		}
	}
	want := map[Topic]int{TopicEvents: 408, TopicStatus: 325, TopicResponse: 333}
	for k, n := range want {
		if counts[k] != n {
			t.Errorf("%s: got %d messages, want %d", k, counts[k], n)
		}
	}
}

func TestDecodeStatusV3HasHardwareFields(t *testing.T) {
	raw := []byte(`{"status":{"productType":"v3","cardInserted":2,"playingStatus":5,"temp":"1083:21:341","nightlightMode":"off"}}`)
	st, err := DecodeStatus(raw)
	if err != nil {
		t.Fatal(err)
	}
	if st.CardInserted != CardRemote || st.PlayingStatus != PlayingActive {
		t.Errorf("got cardInserted=%d playingStatus=%d", st.CardInserted, st.PlayingStatus)
	}
	if st.TempRaw == nil || *st.TempRaw != "1083:21:341" || st.NightlightMode == nil {
		t.Errorf("v3 fields not decoded: %+v", st)
	}
}

func TestDecodeStatusMissingWrapper(t *testing.T) {
	if _, err := DecodeStatus([]byte(`{"batteryLevel":100}`)); err == nil {
		t.Fatal("want error for status without wrapper")
	}
}

func TestDecodeEventsPartial(t *testing.T) {
	ev, err := DecodeEvents([]byte(`{"position":25,"eventUtc":1792439825}`))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Position == nil || *ev.Position != 25 || ev.CardID != nil {
		t.Errorf("partial events decoded wrong: %+v", ev)
	}
}

func TestDecodeEventsSleepTimerAndRequestID(t *testing.T) {
	raw := []byte(`{"sleepTimerActive":true,"sleepTimerSeconds":299,"requestId":"9cf10715-4d88-4cd0-8d08-3a1c1d9b4841"}`)
	var ev Events
	strictDecode(t, raw, &ev)
	if ev.SleepTimerLeft == nil || *ev.SleepTimerLeft != 299 || ev.RequestID == nil {
		t.Errorf("got %+v", ev)
	}
}

func TestDecodeResponseSplitsRequestBody(t *testing.T) {
	r, err := DecodeResponse([]byte(`{"status":{"card-play":"OK","req_body":"{\"uri\":\"https://yoto.io/abc\"}"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.Acks["card-play"] != AckOK || len(r.Acks) != 1 || r.RequestBody == "" {
		t.Errorf("got %+v", r)
	}
}

func TestCaptureTime(t *testing.T) {
	c := Capture{At: 1792271200.5}
	want := time.Date(2026, 10, 17, 21, 6, 40, 500_000_000, time.UTC)
	if got := c.Time(); !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}
}
