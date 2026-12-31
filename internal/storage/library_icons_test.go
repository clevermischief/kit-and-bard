package storage

import (
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestLibraryIconUsesReadsChapterAndOwnTrackIcons(t *testing.T) {
	t.Parallel()
	s, closeStore := colourStore(t, t.TempDir())
	defer closeStore()
	version, added := int64(1), int64(1700000000000)
	card := yoto.LibraryCard{ID: "CardA", Title: "Invented story", Kind: "official", ChangedAt: &version, AddedAt: &added}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{card}, SyncedAt: 1800000000000}); err != nil {
		t.Fatal(err)
	}
	const moon, star = "https://media-secure-v2.api.yotoplay.com/icons/moonmoon", "https://media-secure-v2.api.yotoplay.com/icons/starstar"
	detail := yoto.CardDetail{Card: card, ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "01", Title: "Night", IconURL: moon, Tracks: []yoto.CardTrack{
		{Key: "01", Title: "Same as chapter", IconURL: moon}, {Key: "02", Title: "Own star", IconURL: star}, {Key: "03", Title: "No icon"}}}}}
	if err := s.SaveCardDetail(t.Context(), card.ID, version, detail); err != nil {
		t.Fatal(err)
	}
	uses, err := s.LibraryIconUses(t.Context())
	if err != nil || len(uses) != 2 { // the track showing its chapter's icon, and the one with none, add nothing
		t.Fatalf("%+v %v", uses, err)
	}
	got := map[string]string{}
	for _, u := range uses {
		got[u.Title] = u.IconURL
		if u.CardTitle != "Invented story" || u.AddedAt.UnixMilli() != added {
			t.Fatalf("use %+v", u)
		}
	}
	if got["Night"] != moon || got["Own star"] != star {
		t.Fatalf("uses %v", got)
	}
}
