package library

import (
	"errors"
	"testing"

	"kitandbard/internal/yoto"
)

func navigationDetail() yoto.CardDetail {
	length := int64(120)
	return yoto.CardDetail{Card: yoto.LibraryCard{ID: "A"}, ContentsAvailable: true, Revision: "0123456789012345678901234567890123456789012345678901234567890123",
		Chapters: []yoto.CardChapter{
			{Key: "opaque-first", Tracks: []yoto.CardTrack{{Key: "first", Duration: &length}}},
			{Key: "opaque-middle", Tracks: []yoto.CardTrack{{Key: "one", Duration: &length}, {Key: "two", Duration: &length}}},
			{Key: "opaque-last", Tracks: []yoto.CardTrack{{Key: "last", Duration: &length}}},
		}}
}

func TestChapterNavigationUsesMetadataOrderAndFirstRealTrack(t *testing.T) {
	detail := navigationDetail()
	for _, step := range []struct{ action, chapter, track string }{{"previous", "opaque-middle", "one"}, {"next", "opaque-last", "last"}, {"restart", "opaque-middle", "one"}} {
		selection, err := NavigationSelection(detail, NavigationInput{Action: step.action, ChapterKey: "opaque-middle", TrackKey: "two"})
		if err != nil || selection.CardID != "A" || selection.ChapterKey != step.chapter || selection.TrackKey != step.track || selection.SecondsIn != nil {
			t.Fatal(step, selection, err)
		}
	}
	for _, input := range []NavigationInput{
		{Action: "next", ChapterKey: "opaque-last", TrackKey: "last"},
		{Action: "next", ChapterKey: "opaque-middle", TrackKey: "missing"},
	} {
		if _, err := NavigationSelection(detail, input); !errors.Is(err, ErrNavigationUnavailable) {
			t.Fatal(input, err)
		}
	}
}

// Previous restarts the track from ten seconds in; before that it goes back a track,
// or to the previous chapter's first track; at the card's first track it restarts.
func TestPreviousRestartsAfterTenSeconds(t *testing.T) {
	detail := navigationDetail()
	at := func(seconds int64) *int64 { return &seconds }
	for _, step := range []struct {
		chapter, track string
		position       *int64
		wantChapter    string
		wantTrack      string
		restart        bool
	}{
		{"opaque-middle", "two", at(10), "opaque-middle", "two", true},
		{"opaque-middle", "two", at(9), "opaque-middle", "one", false},
		{"opaque-middle", "one", at(3), "opaque-first", "first", false},
		{"opaque-middle", "one", nil, "opaque-first", "first", false},
		{"opaque-last", "last", at(65), "opaque-last", "last", true},
		{"opaque-first", "first", at(2), "opaque-first", "first", true},
	} {
		selection, err := NavigationSelection(detail, NavigationInput{Action: "previous", ChapterKey: step.chapter, TrackKey: step.track, Position: step.position})
		restarted := selection.SecondsIn != nil && *selection.SecondsIn == 0
		if err != nil || selection.ChapterKey != step.wantChapter || selection.TrackKey != step.wantTrack || restarted != step.restart {
			t.Fatal(step, selection, err)
		}
	}
}

func TestSeekingRejectsStreamsUnknownLengthsAndOutOfRange(t *testing.T) {
	detail := navigationDetail()
	for _, second := range []int{0, 119} {
		selection, err := NavigationSelection(detail, NavigationInput{Action: "seek", ChapterKey: "opaque-middle", TrackKey: "two", Seconds: &second})
		if err != nil || selection.SecondsIn == nil || *selection.SecondsIn != second || selection.TrackKey != "two" {
			t.Fatal(selection, err)
		}
	}
	for _, second := range []int{-1, 120, 121} {
		if _, err := NavigationSelection(detail, NavigationInput{Action: "seek", ChapterKey: "opaque-middle", TrackKey: "two", Seconds: &second}); !errors.Is(err, ErrNavigationUnavailable) {
			t.Fatal(second, err)
		}
	}
	zero := 0
	detail.Chapters[1].Tracks[1].Type = "stream"
	if _, err := NavigationSelection(detail, NavigationInput{Action: "seek", ChapterKey: "opaque-middle", TrackKey: "two", Seconds: &zero}); !errors.Is(err, ErrNavigationUnavailable) {
		t.Fatal(err)
	}
	detail.Chapters[1].Tracks[1].Type = ""
	detail.Chapters[1].Tracks[1].Duration = nil
	if _, err := NavigationSelection(detail, NavigationInput{Action: "seek", ChapterKey: "opaque-middle", TrackKey: "two", Seconds: &zero}); !errors.Is(err, ErrNavigationUnavailable) {
		t.Fatal(err)
	}
}

func TestNavigationRejectsEmptyAndAmbiguousChapterKeys(t *testing.T) {
	input := NavigationInput{Action: "next", ChapterKey: "opaque-middle", TrackKey: "two"}
	for _, mutate := range []func(*yoto.CardDetail){
		func(d *yoto.CardDetail) { d.Chapters[2].Tracks = nil },
		func(d *yoto.CardDetail) { d.Chapters[2].Tracks[0].Key = "" },
		func(d *yoto.CardDetail) { d.Chapters[2].Key = "opaque-middle" },
		func(d *yoto.CardDetail) { d.Chapters[1].Tracks = append(d.Chapters[1].Tracks, d.Chapters[1].Tracks[1]) },
	} {
		detail := navigationDetail()
		mutate(&detail)
		if _, err := NavigationSelection(detail, input); !errors.Is(err, ErrNavigationUnavailable) {
			t.Fatal(detail, err)
		}
	}
}
