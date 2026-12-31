package builder

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"kitandbard/internal/yoto"
)

func TestCardBody(t *testing.T) {
	silent := audioItem("Silence", 0)
	silent.Icon = ""
	radioItem := streamItem("Radio")
	radioItem.Label = " ⭐ "
	card, err := Card("", "  Bedtime  ", "", []Item{audioItem("One", 600.5), radioItem, silent}, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if card.Title != "Bedtime" || card.Content.PlaybackType != "linear" || card.Content.Config.ResumeTimeout != 2592000 || len(card.Content.Chapters) != 3 {
		t.Fatalf("%+v", card)
	}
	assertAudioChapter(t, card.Content.Chapters[0])
	assertStreamChapter(t, card.Content.Chapters[1])
	if card.Content.Chapters[2].Tracks[0].Duration != 1 {
		t.Fatal("a silent clip must still report a length")
	}
	if card.Content.Chapters[2].OverlayLabel != "3" || card.Metadata.Media.Duration != 600.5+1 || card.Metadata.Media.FileSize != 2000 {
		t.Fatalf("totals %+v", card.Metadata.Media)
	}
}

func assertStreamChapter(t *testing.T, radio yoto.Chapter) {
	t.Helper()
	if radio.Key != "02" || radio.OverlayLabel != "⭐" || radio.Tracks[0].OverlayLabel != "⭐" || radio.Duration != 0 || radio.FileSize != 0 ||
		radio.Tracks[0].Format != "mp3" || radio.Display != nil {
		t.Fatalf("stream chapter %+v", radio)
	}
}

func assertAudioChapter(t *testing.T, one yoto.Chapter) {
	t.Helper()
	tr := one.Tracks[0]
	if one.Key != "01" || one.OverlayLabel != "1" || tr.Key != "01" || tr.Type != "audio" || tr.Format != "opus" ||
		tr.TrackURL != "yoto:#abc123" || tr.Duration != 600.5 || one.Display.Icon16x16 != "yoto:#icon_1" || tr.Display.Icon16x16 != "yoto:#icon_1" {
		t.Fatalf("audio chapter %+v", one)
	}
}

// A stream track with duration or fileSize saves but never links; its chapter has
// neither either, because the player decides how long a stream plays.
func TestStreamTrackJSONHasNoLengthOrSize(t *testing.T) {
	card, err := Card("card1", "Radio", "", []Item{streamItem("Live")}, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		CardID  string `json:"cardId"`
		Content struct {
			Chapters []map[string]any `json:"chapters"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	chapter := raw.Content.Chapters[0]
	tracks, _ := chapter["tracks"].([]any)
	track, _ := tracks[0].(map[string]any)
	for _, key := range []string{"duration", "fileSize"} {
		if _, present := track[key]; present {
			t.Errorf("stream track carries %s: %s", key, body)
		}
		if _, present := chapter[key]; present {
			t.Errorf("stream chapter carries %s: %s", key, body)
		}
	}
	if raw.CardID != "card1" || track["type"] != "stream" {
		t.Fatalf("%s", body)
	}
}

func TestCardRefusesInvalidOrOversizedItems(t *testing.T) {
	if _, err := Card("", "", "", []Item{audioItem("One", 1)}, DefaultLimits()); !errors.Is(err, ErrInvalid) {
		t.Fatal("untitled card accepted", err)
	}
	lim := DefaultLimits()
	lim.Tracks = 2
	if _, err := Card("", "Many", "", []Item{audioItem("1", 1), audioItem("2", 1), audioItem("3", 1)}, lim); !errors.Is(err, ErrInvalid) {
		t.Fatal("card over the track limit accepted", err)
	}
}

func TestPlanSpreadsByTracksAndLength(t *testing.T) {
	lim := DefaultLimits()
	var items []Item
	for i := range 230 {
		items = append(items, audioItem(fmt.Sprint(i), 10))
	}
	parts := Plan(items, lim)
	if len(parts) != 3 || len(parts[0].Items) != 100 || len(parts[2].Items) != 30 || parts[2].Number != 3 || parts[0].Of != 3 {
		t.Fatalf("by tracks: %d parts", len(parts))
	}
	if parts[1].Items[0].Title != "100" {
		t.Fatal("order not kept")
	}
	// A 10-hour book in 50-minute files: six files fill five hours.
	items = nil
	for i := range 12 {
		items = append(items, audioItem(fmt.Sprint(i), 50*60))
	}
	parts = Plan(items, lim)
	if len(parts) != 2 || len(parts[0].Items) != 6 || len(parts[1].Items) != 6 {
		t.Fatalf("by length: %v", len(parts))
	}
	if one := Plan([]Item{streamItem("Radio")}, lim); len(one) != 1 || one[0].Of != 1 {
		t.Fatal("a short draft is one card")
	}
	if Plan(nil, lim) != nil {
		t.Fatal("no items, no cards")
	}
}

func TestPlanSpreadsBySizeAndIgnoresStreams(t *testing.T) {
	lim := DefaultLimits()
	// 90 MB files: five fill 450 MB, a sixth would pass 500 MB.
	var items []Item
	for i := range 7 {
		it := audioItem(fmt.Sprint(i), 60)
		it.Audio.FileSize = 90 << 20
		items = append(items, it)
	}
	if parts := Plan(items, lim); len(parts) != 2 || len(parts[0].Items) != 5 {
		t.Fatalf("by size: %d parts", len(parts))
	}
	// Streams add no length: 200 hours of declared radio is still one card of tracks.
	items = nil
	for i := range 40 {
		items = append(items, streamItem(fmt.Sprint(i)))
	}
	if len(Plan(items, lim)) != 1 {
		t.Fatal("streams must not count towards a card's length")
	}
}

func TestChapterCarriesBothIcons(t *testing.T) {
	it := Item{Title: "Moon", Icon: "yoto:#icon_1", WebIcon: "http://lab.home/moon.png", Stream: &Stream{URL: "https://radio.example/live"}}
	ch := Chapter(1, it)
	for _, d := range []*yoto.Display{ch.Display, ch.Tracks[0].Display} {
		if d == nil || d.Icon16x16 != "yoto:#icon_1" || d.IconURL16x16 != "http://lab.home/moon.png" {
			t.Fatalf("display %+v", d)
		}
	}
	it.Icon = ""
	if d := Chapter(1, it).Display; d == nil || d.Icon16x16 != "" || d.IconURL16x16 != "http://lab.home/moon.png" {
		t.Fatalf("web icon alone %+v", d)
	}
}
