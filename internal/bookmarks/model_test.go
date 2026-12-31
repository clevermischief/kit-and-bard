package bookmarks

import (
	"kitandbard/internal/yoto"
	"testing"
)

func TestResumeAndRestartUseCurrentExactTrackAndOffset(t *testing.T) {
	length := int64(300)
	detail := yoto.CardDetail{Card: yoto.LibraryCard{ID: "A"}, ContentsAvailable: true, Revision: "revision", Chapters: []yoto.CardChapter{{Key: "chapter", Tracks: []yoto.CardTrack{{Key: "track", Duration: &length}}}}}
	p := &Point{CardID: "A", ChapterKey: "chapter", TrackKey: "track", Position: 123}
	selection, err := Selection(detail, p)
	if err != nil || selection.SecondsIn == nil || *selection.SecondsIn != 123 || selection.TrackKey != "track" {
		t.Fatal(selection, err)
	}
	start, err := Selection(detail, nil)
	if err != nil || *start.SecondsIn != 0 || start.ChapterKey != "chapter" {
		t.Fatal(start, err)
	}
	p.Position = 300
	if _, err := Selection(detail, p); err == nil {
		t.Fatal("completed/out of range track admitted")
	}
	p.Position = 10
	detail.Chapters[0].Tracks[0].Type = "stream"
	if _, err := Selection(detail, p); err == nil {
		t.Fatal("stream seek admitted")
	}
}
