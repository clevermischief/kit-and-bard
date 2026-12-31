package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

func TestPlayerHeadphoneConnections(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		wired, bluetooth *bool
		want             string
	}{
		{&on, &off, "wired"}, {nil, &on, "bluetooth"}, {&on, &on, "both"}, {&off, &off, "none"},
		{nil, nil, ""}, {&off, nil, ""},
	} {
		s := actor.Snapshot{Connection: "online", Power: &actor.Power{Headphones: tc.wired, Bluetooth: tc.bluetooth}}
		if got := ProjectPlayer(s, nil).HeadphoneConnection; got != tc.want {
			t.Fatalf("headphone connection %q, want %q", got, tc.want)
		}
		s.Connection = "offline"
		if ProjectPlayer(s, nil).HeadphoneConnection != "" {
			t.Fatal("offline player displayed headphones")
		}
	}
}

func TestPlayerProjectionUsesMetadataWithoutGuessingOrLeakingProtocolIDs(t *testing.T) {
	at := time.Unix(1800000000, 0)
	p, err := actor.Decode(yoto.TopicStatus, []byte(`{"status":{"activeCard":"private-card-id","cardInserted":4,"playingStatus":5,"batteryLevel":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := actor.Apply(actor.New(actor.Identity{ID: "dev-test", Name: "Test"}), p, at)
	v := ProjectPlayer(actor.Project(s, at), map[string]string{"private-card-id": "Sample tone"})
	if v.CardPresence != "alarm" || v.CardTitle != "Sample tone" || v.LastCard != "" || v.Battery == nil || *v.Battery != 0 {
		t.Fatal(v)
	}
	v = ProjectPlayer(actor.Project(s, at), nil)
	if v.CardTitle != "" || v.LastCard != "" {
		t.Fatal("guessed a card title without metadata")
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "private-card-id") {
		t.Fatal("raw protocol ID leaked into the presentation contract")
	}
	v = ProjectPlayer(actor.Project(s, at.Add(actor.FreshFor)), map[string]string{"private-card-id": "Sample tone"})
	if v.Connection != "offline" || v.CardTitle != "" || v.LastCard != "" || v.CardPresence != "unknown" {
		t.Fatal("expired card remained current", v)
	}
}
