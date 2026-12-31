package history

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

type claimRepository struct {
	memoryRepository
	claims []HeardClaim
}

func (c *claimRepository) ClaimHeard(_ context.Context, claims []HeardClaim, _ time.Time) error {
	c.claims = append(c.claims, claims...)
	return nil
}

func TestJukeboxChildIsClaimedForTheEntriesItsPlayStarts(t *testing.T) {
	repo := &claimRepository{memoryRepository: memoryRepository{entries: make(map[string]Entry)}}
	clock := time.UnixMilli(1000000)
	s, err := New(t.Context(), repo, "one", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	s.RecordPlaySend(actor.PlaySend{ID: "jukebox:1", PlayerID: "p", CardID: "card", SentAt: 999000, Listener: 4})
	s.RecordPlaySend(actor.PlaySend{ID: "dashboard:1", PlayerID: "q", CardID: "card", SentAt: 999000})
	played := report(1000000)
	played.PlaybackSource, played.PlaySendID = "kit_and_bard", "jukebox:1"
	other := report(1000000)
	other.Player.ID, other.PlaybackSource, other.PlaySendID = "q", "kit_and_bard", "dashboard:1"
	s.Update("ready", []actor.Snapshot{played, other})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.claims) != 1 || repo.claims[0].Listener != 4 || repo.entries[repo.claims[0].EntryID].PlayerID != "p" {
		t.Fatalf("claims %+v", repo.claims)
	}

	// After half a day the play's child is forgotten.
	clock = clock.Add(claimKeep + time.Minute)
	s.RecordPlaySend(actor.PlaySend{ID: "jukebox:2", PlayerID: "p", CardID: "card", SentAt: clock.UnixMilli(), Listener: 5})
	if _, ok := s.claims["jukebox:1"]; ok || len(s.claims) != 1 {
		t.Fatalf("claims kept %+v", s.claims)
	}
}
