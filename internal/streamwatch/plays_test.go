package streamwatch

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"
)

func TestPlaysRecordOncePerPlayAndReload(t *testing.T) {
	now := time.Unix(1800000000, 0)
	repository := &memory{values: map[string]json.RawMessage{}}
	plays, err := NewPlays(t.Context(), PlayOptions{Repository: repository, Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	player := Observation{PlayerID: "p1", CardID: "CardA", ChapterKey: "c1", TrackKey: "t1", Online: true, Stream: true}
	plays.Observe(t.Context(), []Observation{player})
	if !plays.Last("CardA", "c1", "t1").IsZero() {
		t.Fatal("a stream track that never reported streaming was recorded")
	}
	player.StreamingSince = now
	plays.Observe(t.Context(), []Observation{player})
	first := now
	now = now.Add(time.Minute)
	plays.Observe(t.Context(), []Observation{player})
	if got := plays.Last("CardA", "c1", "t1"); !got.Equal(first) {
		t.Fatalf("same play recorded again: %v", got)
	}
	waitFor(t, func() bool {
		repository.mu.Lock()
		defer repository.mu.Unlock()
		return len(repository.values[PlaysKey]) > 0
	})
	reloaded, err := NewPlays(t.Context(), PlayOptions{Repository: repository, Now: time.Now, Logger: slog.New(slog.DiscardHandler)})
	if err != nil || !reloaded.Last("CardA", "c1", "t1").Equal(first) {
		t.Fatal("play not reloaded", err)
	}
	player.StreamingSince, player.TrackKey = now, "t2"
	plays.Observe(t.Context(), []Observation{player, {PlayerID: "p2", CardID: "bad/id", ChapterKey: "c1", TrackKey: "t1", Online: true, Stream: true, StreamingSince: now}})
	if !plays.Last("CardA", "c1", "t2").Equal(now) || !plays.Last("bad/id", "c1", "t1").IsZero() {
		t.Fatal("new track or invalid card handled wrongly")
	}
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
