package server

import (
	"encoding/json"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

func TestPresentationUsesChapterOrderAndSeparatesSlotFromPlayback(t *testing.T) {
	s := actor.Snapshot{Connection: "online", CardID: "CardA", SlotCardID: "CardB", ChapterKey: "random-first"}
	metadata := map[string]*yoto.CardPresentation{
		"CardA": {CoverURL: "https://card-content.yotoplay.com/a.jpg", ChapterKeys: []string{"random-second", "random-first"}},
		"CardB": {CoverURL: "https://card-content.yotoplay.com/b.jpg"},
	}
	view := ProjectPlayer(s, map[string]string{"CardA": "Playing", "CardB": "Inserted"})
	DecoratePlayer(&view, s, metadata)
	if !view.CardInserted || view.SlotCardTitle != "Inserted" || view.ChapterNumber != 2 || view.CoverURL == view.SlotCoverURL {
		t.Fatal("slot artwork or opaque chapter ordinal incorrect")
	}
	s.ChapterKey = "01"
	view = ProjectPlayer(s, nil)
	DecoratePlayer(&view, s, metadata)
	if view.ChapterNumber != 0 {
		t.Fatal("guessed a number from an opaque key")
	}
	s.Connection = "offline"
	view = ProjectPlayer(s, nil)
	DecoratePlayer(&view, s, metadata)
	if view.CardInserted || view.CoverURL != "" || view.SlotCoverURL != "" {
		t.Fatal("offline illustration retained a card")
	}
}

func TestPlayingCardCanBeInspectedBetweenSlotReports(t *testing.T) {
	s := actor.Snapshot{Connection: "online", Playback: "playing", CardPresence: "unknown", CardID: "Playing", SlotCardID: "Inserted"}
	v := ProjectPlayer(s, nil)
	if v.DisplayCardID != "Playing" || v.ActiveCardID != "" || !v.CardInserted {
		t.Fatalf("inspectable playback changed command or slot evidence: %+v", v)
	}
	s.CardPresence = "alarm"
	if ProjectPlayer(s, nil).DisplayCardID != "" {
		t.Fatal("alarm sound became an inspectable family card")
	}
}

func TestPresentationIconPrefersTrackThenChapter(t *testing.T) {
	icon := "https://media-secure-v2.api.yotoplay.com/icons/"
	s := actor.Snapshot{Connection: "online", CardID: "CardA", ChapterKey: "c1", TrackKey: "t1"}
	metadata := map[string]*yoto.CardPresentation{"CardA": {Icons: map[[2]string]string{
		{"c1", "t1"}: icon + "trackicon1", {"c1", ""}: icon + "chaptericon", {"c2", ""}: icon + "othericon",
	}}}
	view := ProjectPlayer(s, nil)
	DecoratePlayer(&view, s, metadata)
	if view.IconURL != icon+"trackicon1" {
		t.Fatal("track icon not preferred", view.IconURL)
	}
	s.TrackKey = "t2"
	view = ProjectPlayer(s, nil)
	DecoratePlayer(&view, s, metadata)
	if view.IconURL != icon+"chaptericon" {
		t.Fatal("chapter icon not used for an unlisted track", view.IconURL)
	}
	s.ChapterKey = ""
	view = ProjectPlayer(s, nil)
	DecoratePlayer(&view, s, metadata)
	if view.IconURL != "" {
		t.Fatal("icon guessed without a chapter")
	}
}

func TestLastCardArtworkDoesNotGrantPlaybackOrRevealGifts(t *testing.T) {
	s := actor.Snapshot{Connection: "offline", LastCardID: "LastCard"}
	view := ProjectPlayer(s, map[string]string{"LastCard": "A story"})
	cover := "https://card-content.yotoplay.com/last.jpg"
	DecoratePlayer(&view, s, map[string]*yoto.CardPresentation{"LastCard": {CoverURL: cover}})
	fields := func() map[string]any {
		t.Helper()
		data, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := fields()
	if before["last_card_id"] != "LastCard" || before["last_cover_url"] != cover {
		t.Fatalf("last card is missing its identity or cover: %v / %v", before["last_card_id"], before["last_cover_url"])
	}
	if view.ActiveCardID != "" || view.CoverURL != "" || view.PlaybackControllable || view.CardStartControllable {
		t.Fatal("remembered artwork became current playback evidence")
	}
	MaskPlayerGifts(&view, s, func(id string) bool { return id == "LastCard" })
	after := fields()
	if view.LastCard != "" || after["last_card_id"] != nil || after["last_cover_url"] != nil {
		t.Fatal("gift identity or cover appeared in last-used playback")
	}
}
