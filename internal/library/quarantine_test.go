package library

import (
	"context"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

type giftPlayStore struct {
	plays map[string]int64
}

func (*giftPlayStore) SaveEmbargoPolicy(context.Context, EmbargoPolicy) error             { return nil }
func (*giftPlayStore) SetCardEmbargo(context.Context, GiftRef, int64, int64, int64) error { return nil }
func (*giftPlayStore) ExpireEmbargoes(context.Context, int64) error                       { return nil }
func (*giftPlayStore) SetQuarantine(context.Context, bool) error                          { return nil }
func (*giftPlayStore) ReleaseGifts(context.Context, []GiftRef) error                      { return nil }
func (*giftPlayStore) HoldGifts(context.Context, []GiftRef, int64) error                  { return nil }
func (s *giftPlayStore) ReleasePlayedGifts(_ context.Context, plays map[string]int64) (bool, error) {
	s.plays = plays
	return false, nil
}

func TestGiftReleaseRequiresFreshMatchingPlayback(t *testing.T) {
	now := time.Unix(200, 0)
	at := now.UnixMilli()
	store := &giftPlayStore{}
	var version uint64
	s, err := New(Options{
		Repository:     &memoryLibrary{},
		Fetch:          func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		Ready:          func(context.Context) bool { return true },
		Now:            func() time.Time { return now },
		AccountVersion: func() uint64 { return version },
		Quarantine:     store,
		Embargo:        store,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.ObserveGiftPlays([]actor.Snapshot{
		{Connection: "online", Playback: "paused", CardPresence: "physical", CardID: "Paused", CardObservedAt: at, PlaybackObservedAt: at},
		{Connection: "online", Playback: "playing", CardPresence: "physical", CardID: "Physical", CardObservedAt: at, PlaybackObservedAt: at},
		{Connection: "online", Playback: "playing", CardPresence: "remote", CardID: "Remote", CardObservedAt: at, PlaybackObservedAt: at},
		{Connection: "online", Playback: "playing", CardID: "Changed", CardObservedAt: at, PlaybackObservedAt: at - 1},
		{Connection: "online", Playback: "playing", CardID: "Expired", CardObservedAt: 1, PlaybackObservedAt: 1},
	})
	s.applyGiftPlays(t.Context(), actor.FreshFor)
	if len(store.plays) != 2 || store.plays["Remote"] != at || store.plays["Physical"] != at {
		t.Fatalf("unexpected release evidence: %v", store.plays)
	}
	store.plays = nil
	now = now.Add(15 * time.Minute)
	if _, err := s.Sync(t.Context()); err != nil || store.plays["Physical"] != at {
		t.Fatalf("later membership sync lost observed playback: %v", err)
	}
	store.plays = nil
	version++
	s.applyGiftPlays(t.Context(), actor.FreshFor)
	if store.plays != nil {
		t.Fatal("previous authorization supplied release evidence")
	}
}
