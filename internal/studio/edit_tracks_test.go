package studio

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/builder"
)

// Tracks added to chapters of an edited card go after the tracks they have, which keep
// their keys and fields.
func TestEditedCardAddsTracksToChapters(t *testing.T) {
	d, _ := draftFromCard(ownBody(t, time.Time{}))
	one := d.Items[0]
	d.Items[0] = builder.Item{Title: one.Title, Icon: one.Icon, Chapter: one.Chapter, Tracks: []builder.Track{{Key: one.Track, Title: one.Title, Kept: &builder.Kept{Tracks: 1}},
		{Title: "Encore", Audio: &builder.AudioRef{SHA256: "ddd", Format: "opus", Duration: 30, FileSize: 500}}}}
	d.Items[1].Tracks = append(d.Items[1].Tracks, builder.Track{Title: "Live", Icon: "yoto:#live", Stream: &builder.Stream{URL: "https://radio.example/live"}})
	body, totals, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil || totals.tracks != 5 || totals.seconds != 230.5 || totals.bytes != 3500 {
		t.Fatal(totals, err)
	}
	checkAddedTracks(t, body)
}

type editedBody struct {
	Content struct {
		Chapters []struct {
			Key      string           `json:"key"`
			Duration float64          `json:"duration"`
			Tracks   []map[string]any `json:"tracks"`
		} `json:"chapters"`
	} `json:"content"`
}

func checkAddedTracks(t *testing.T, body []byte) {
	t.Helper()
	var card editedBody
	if err := json.Unmarshal(body, &card); err != nil {
		t.Fatal(err)
	}
	one, two := card.Content.Chapters[0], card.Content.Chapters[1]
	if len(one.Tracks) != 2 || one.Tracks[0]["trackUrl"] != "yoto:#aaa" || one.Tracks[0]["events"] == nil {
		t.Fatalf("first chapter's own track changed: %v", one.Tracks)
	}
	if one.Tracks[1]["key"] != "02" || one.Tracks[1]["title"] != "Encore" || one.Tracks[1]["overlayLabel"] != "1" || one.Duration != 90 {
		t.Fatalf("added track %v, chapter %v s", one.Tracks[1], one.Duration)
	}
	checkAddedStream(t, two.Tracks)
}

func checkAddedStream(t *testing.T, tracks []map[string]any) {
	t.Helper()
	if len(tracks) != 3 {
		t.Fatalf("stream track added to a kept chapter: %v", tracks)
	}
	added := tracks[2]
	if added["key"] != "03" || added["type"] != "stream" || added["duration"] != nil || added["overlayLabel"] != "B" {
		t.Fatalf("stream track added to a kept chapter: %v", tracks)
	}
	if display, _ := added["display"].(map[string]any); display["icon16x16"] != "yoto:#live" {
		t.Fatalf("added track's icon: %v", added)
	}
}

// An edited chapter's own tracks can be renamed, given an icon, reordered and removed; each
// keeps its key and every field the builder does not set.
func TestEditedCardEditsExistingTracks(t *testing.T) {
	d, _ := draftFromCard(ownBody(t, time.Time{}))
	two := d.Items[1].Tracks
	two[1].Title, two[1].Icon = "Part two", "yoto:#partTwo"
	d.Items[1].Tracks = []builder.Track{two[1]} // Part 1 removed, Part 2 renamed
	body, totals, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil || totals.tracks != 2 || totals.seconds != 130.5 {
		t.Fatal(totals, err)
	}
	var card editedBody
	if err := json.Unmarshal(body, &card); err != nil {
		t.Fatal(err)
	}
	tracks := card.Content.Chapters[1].Tracks
	display, _ := tracks[0]["display"].(map[string]any)
	if len(tracks) != 1 || tracks[0]["key"] != "02" || tracks[0]["title"] != "Part two" || tracks[0]["trackUrl"] != "yoto:#ccc" || display["icon16x16"] != "yoto:#partTwo" {
		t.Fatalf("edited tracks %v", tracks)
	}
	d.Items[1].Tracks = []builder.Track{{Key: "09", Title: "Gone", Kept: &builder.Kept{Tracks: 1}}}
	if _, _, err := editedCard([]byte(sourceCard), "cardA", d); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a key the chapter does not have: %v", err)
	}
}

// A chapter of one track takes the draft's new source on save: a stream address in place
// of a file (no length or size on track or chapter), then a new address. Before, only
// the title and icon were saved and the old address stayed.
func TestEditedCardReplacesAChaptersOneSource(t *testing.T) {
	d, _ := draftFromCard(ownBody(t, time.Time{}))
	d.Items[0].Audio, d.Items[0].Stream = nil, &builder.Stream{URL: "https://example.com/new.mp3", Format: "mp3"}
	body, _, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil {
		t.Fatal(err)
	}
	var card struct {
		Content struct {
			Chapters []map[string]any `json:"chapters"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &card); err != nil {
		t.Fatal(err)
	}
	one := card.Content.Chapters[0]
	tracks, _ := one["tracks"].([]any)
	track, _ := tracks[0].(map[string]any)
	if track["type"] != "stream" || track["trackUrl"] != "https://example.com/new.mp3" || track["key"] != "01" || track["events"] == nil {
		t.Fatalf("replaced track %v", track)
	}
	assertNoLength(t, one, track)
	d.Items[0].Audio, d.Items[0].Stream = &builder.AudioRef{SHA256: "ddd", Format: "opus", Duration: 90, FileSize: 2000}, nil
	body, totals, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil || totals.seconds != 230.5 {
		t.Fatal(totals, err)
	}
	var edited editedBody
	if err := json.Unmarshal(body, &edited); err != nil {
		t.Fatal(err)
	}
	if got := edited.Content.Chapters[0]; got.Duration != 90 || got.Tracks[0]["trackUrl"] != "yoto:#ddd" || got.Tracks[0]["type"] != "audio" {
		t.Fatalf("new file on a chapter %+v", got)
	}
}

func assertNoLength(t *testing.T, objects ...map[string]any) {
	t.Helper()
	for _, m := range objects {
		for _, field := range []string{"duration", "fileSize"} {
			if _, has := m[field]; has {
				t.Fatalf("a stream carries %s: %v", field, m)
			}
		}
	}
}
