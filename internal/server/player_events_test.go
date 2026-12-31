package server

import (
	"fmt"
	"strings"
	"testing"
)

func testEvents(t *testing.T) *PlayerEvents {
	t.Helper()
	b, err := NewPlayerEvents("test-process")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func publishNumber(b *PlayerEvents, n int) {
	b.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: fmt.Sprint(n)}}})
}

func TestSnapshotResumeCoalescingAndOwnership(t *testing.T) {
	b := testEvents(t)
	client, err := b.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	initial := <-client.queue
	for i := 1; i <= 90; i++ {
		publishNumber(b, i)
	}
	if len(client.queue) > 32 {
		t.Fatal("unbounded browser queue")
	}
	var last playerEvent
	for len(client.queue) > 0 {
		last = <-client.queue
	}
	if !strings.Contains(last.data, `"id":"90"`) {
		t.Fatal("slow consumer did not catch up to the full newest snapshot")
	}
	resumed, err := b.subscribe(initial.id)
	if err != nil {
		t.Fatal(err)
	}
	if event := <-resumed.queue; event.id != last.id {
		t.Fatal("long gap did not coalesce to latest")
	}
	publishNumber(b, 91)
	resumed, err = b.subscribe(last.id)
	if err != nil {
		t.Fatal(err)
	}
	if event := <-resumed.queue; !strings.Contains(event.data, `"id":"91"`) {
		t.Fatal("resume skipped a missed event")
	}
	copy := b.Current()
	copy.Players[0].Name = "mutated"
	if b.Current().Players[0].Name != "" {
		t.Fatal("REST caller mutated broker state")
	}
	b.unsubscribe(client)
}

func TestUnknownExpiredAndCurrentIDsAlwaysYieldSnapshot(t *testing.T) {
	b := testEvents(t)
	old := b.latest.id
	for i := 0; i < playerEventHistory+1; i++ {
		publishNumber(b, i)
	}
	for _, id := range []string{"", "other-process:42", "bad\ninjection", old, b.latest.id} {
		client, err := b.subscribe(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(client.queue) != 1 || (<-client.queue).id != b.latest.id {
			t.Fatalf("%q did not receive current snapshot", id)
		}
		b.unsubscribe(client)
	}
	if len(b.history) != playerEventHistory {
		t.Fatal("unbounded event history")
	}
}

func TestBrokenSignInClearsHistoryAndShutdownReleasesSubscribers(t *testing.T) {
	b := testEvents(t)
	publishNumber(b, 1)
	old := b.latest.id
	b.Publish(PlayerList{Status: "needs_sign_in", Players: []PlayerView{}})
	client, err := b.subscribe(old)
	if err != nil {
		t.Fatal(err)
	}
	if event := <-client.queue; strings.Contains(event.data, `"id":"1"`) || len(b.history) != 1 {
		t.Fatal("replayed previous account data")
	}
	b.Close()
	select {
	case <-client.done:
	default:
		t.Fatal("shutdown did not release stream")
	}
	if _, err := b.subscribe(""); err == nil {
		t.Fatal("accepted a stream during shutdown")
	}
}

func TestBrowserAdmissionIsBounded(t *testing.T) {
	b := testEvents(t)
	for i := 0; i < 64; i++ {
		if _, err := b.subscribe(""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.subscribe(""); err == nil {
		t.Fatal("unbounded subscribers")
	}
}

// The player runtime asks quiet players for news while a browser holds the
// stream, and once more for each stream opened.
func TestWatchingCountsOpenStreamsAndArrivals(t *testing.T) {
	b := testEvents(t)
	if watching, arrivals := b.Watching(); watching || arrivals != 0 {
		t.Fatalf("watched before any browser: %v %d", watching, arrivals)
	}
	first, err := b.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	if watching, arrivals := b.Watching(); !watching || arrivals != 2 {
		t.Fatalf("two streams: %v %d", watching, arrivals)
	}
	b.unsubscribe(first)
	b.unsubscribe(second)
	if watching, arrivals := b.Watching(); watching || arrivals != 2 {
		t.Fatalf("closed streams still watch, or arrivals went back: %v %d", watching, arrivals)
	}
}
