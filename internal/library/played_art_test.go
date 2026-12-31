package library

import (
	"context"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestPlayedArtUsesOnlyKeptDataAndTheItemsOwnIconAndLabel(t *testing.T) {
	changed := int64(1700000000000)
	repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{
		{ID: "CardA", Title: "Story", Kind: "official", CoverURL: "https://card-content.yotoplay.com/a.jpg", ChangedAt: &changed},
		{ID: "CardB", Title: "Unread", Kind: "official"},
	}}}
	loads := map[string]int{}
	s, err := New(Options{Repository: repo, AccountVersion: func() uint64 { return 0 }, Now: func() time.Time { return time.Unix(1800000000, 0) },
		Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		FetchDetail: func(context.Context, string) (yoto.CardDetail, error) {
			t.Fatal("Activity art read Yoto")
			return yoto.CardDetail{}, nil
		},
		LoadDetail: keptDetails(loads, changed)})
	if err != nil {
		t.Fatal(err)
	}
	art := s.PlayedArt(t.Context(), []PlayedItem{
		{Card: "CardA", Chapter: "intro"}, {Card: "CardA", Chapter: "menu", Track: "a"}, {Card: "CardA", Chapter: "menu", Track: "web"},
		{Card: "CardA", Chapter: "gone"}, {Card: "CardB", Chapter: "x"}, {Card: "NotMine", Chapter: "x"}, {},
	})
	checkPlayedArt(t, art)
	if loads["CardA"] != 1 || loads["NotMine"] != 0 {
		t.Fatalf("details read once per card, never for foreign cards: %v", loads)
	}
}

// keptDetails is a saved-details store holding one card's details at one version.
func keptDetails(loads map[string]int, changed int64) func(context.Context, string, int64) (yoto.CardDetail, bool, error) {
	return func(_ context.Context, id string, version int64) (yoto.CardDetail, bool, error) {
		loads[id]++
		if id != "CardA" || version != changed {
			return yoto.CardDetail{}, false, nil
		}
		return yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA"}, Chapters: []yoto.CardChapter{
			{Key: "intro", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/intro000"},
			{Key: "menu", Label: "0", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/menu0000", Tracks: []yoto.CardTrack{
				{Key: "a", Label: "S", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/track000"}, {Key: "web", WebIcon: true}}},
		}}, true, nil
	}
}

// checkPlayedArt: the track's own icon and label win, then its chapter's; a card with no
// kept details or outside the library gets nothing beyond what is known.
func checkPlayedArt(t *testing.T, art []PlayedArt) {
	t.Helper()
	if art[0].CoverURL != "https://card-content.yotoplay.com/a.jpg" || art[0].Label != "" || art[0].IconURL == "" {
		t.Fatalf("unlabelled introduction %+v", art[0])
	}
	if art[1].Label != "S" || art[1].IconURL != "https://media-secure-v2.api.yotoplay.com/icons/track000" {
		t.Fatalf("track's own icon and label %+v", art[1])
	}
	if art[2].Label != "0" || !art[2].WebIcon {
		t.Fatalf("web icon track falls back to its chapter's label %+v", art[2])
	}
	if art[3].IconURL != "" || art[3].Label != "" || art[3].CoverURL == "" {
		t.Fatalf("unknown chapter keeps only the cover %+v", art[3])
	}
	if art[4].CoverURL != "" || art[4].IconURL != "" || art[5] != (PlayedArt{}) || art[6] != (PlayedArt{}) {
		t.Fatalf("cards without kept details or outside the library %+v", art[4:])
	}
}
