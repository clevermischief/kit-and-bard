package builder

import (
	"encoding/json"
	"strings"
	"testing"

	"kitandbard/internal/yoto"
)

func remoteChapter() Item {
	return Item{Title: "Remote", Icon: "yoto:#chapter", Tracks: []Track{
		{Title: "Resume", Stream: &Stream{URL: "https://bridge.test/resume.mp3"}},
		{Title: "Back 30", Icon: "yoto:#back", Stream: &Stream{URL: "https://bridge.test/back-30.mp3", Format: "mp3"}},
		{Title: "Song", Audio: &AudioRef{SHA256: "abc", Format: "aac", Duration: 30, FileSize: 900}},
	}}
}

func TestChapterWithTracks(t *testing.T) {
	ch := Chapter(2, remoteChapter())
	if ch.Key != "02" || ch.Title != "Remote" || len(ch.Tracks) != 3 {
		t.Fatalf("chapter %+v", ch)
	}
	checkRemoteTracks(t, ch.Tracks)
	if ch.Duration != 30 || ch.FileSize != 900 {
		t.Fatalf("chapter %v s %v B", ch.Duration, ch.FileSize)
	}
	body, _ := json.Marshal(ch.Tracks[:2])
	if strings.Contains(string(body), "duration") || strings.Contains(string(body), "fileSize") {
		t.Fatalf("a stream track carries a length or size: %s", body)
	}
}

func checkRemoteTracks(t *testing.T, tracks []yoto.Track) {
	t.Helper()
	resume, back, song := tracks[0], tracks[1], tracks[2]
	if resume.Key != "01" || resume.Title != "Resume" || resume.Display.Icon16x16 != "yoto:#chapter" || resume.OverlayLabel != "2" {
		t.Fatalf("first track %+v", resume)
	}
	if back.Key != "02" || back.Display.Icon16x16 != "yoto:#back" || back.Type != "stream" || back.Format != "mp3" {
		t.Fatalf("second track %+v", back)
	}
	if song.Type != "audio" || song.TrackURL != "yoto:#abc" {
		t.Fatalf("audio track %+v", song)
	}
}

func TestTracksCountOnTheCard(t *testing.T) {
	it := remoteChapter()
	if it.TrackCount() != 3 || it.Seconds() != 30 || it.Bytes() != 900 {
		t.Fatalf("new chapter: %d tracks %v s %d B", it.TrackCount(), it.Seconds(), it.Bytes())
	}
	edited := Item{Title: "Old", Chapter: "01", Tracks: append([]Track{{Key: "01", Title: "Kept", Kept: &Kept{Tracks: 1, Seconds: 10, Bytes: 5}}}, it.Tracks...)}
	if edited.TrackCount() != 4 || edited.Seconds() != 40 || edited.Bytes() != 905 {
		t.Fatalf("edited chapter: %d tracks %v s %d B", edited.TrackCount(), edited.Seconds(), edited.Bytes())
	}
	if p := Validate(Draft{Title: "Card", Items: []Item{edited}}, DefaultLimits()); len(p) != 0 {
		t.Fatalf("an edited chapter's kept track needs no audio here: %v", p)
	}
	edited.Chapter = ""
	if p := Validate(Draft{Title: "Card", Items: []Item{edited}}, DefaultLimits()); len(p) != 1 || p[0].Track != 1 {
		t.Fatalf("a kept track on a new chapter: %v", p)
	}
	lim := DefaultLimits()
	lim.Tracks = 4
	parts := Plan([]Item{audioOnly("A"), it, audioOnly("B")}, lim)
	if len(parts) != 2 || len(parts[0].Items) != 2 {
		t.Fatalf("a chapter's tracks stay on one card: %+v", parts)
	}
}

func audioOnly(title string) Item {
	return Item{Title: title, Audio: &AudioRef{SHA256: "x" + title, Format: "mp3", Duration: 5, FileSize: 10}}
}

func TestValidateTracks(t *testing.T) {
	it := remoteChapter()
	it.Tracks[1].Title = " "
	it.Tracks[2] = Track{Title: "Pending", Upload: "u1"}
	it.Stream = &Stream{URL: "https://bridge.test/also"}
	got := Validate(Draft{Title: "Card", Items: []Item{it}}, DefaultLimits())
	want := Problems{
		{Item: 1, Code: CodeSourceAndTracks},
		{Item: 1, Track: 2, Code: CodeItemTitleMissing},
		{Item: 1, Track: 3, Code: CodeAudioPending},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	lim := DefaultLimits()
	lim.Tracks = 2
	if p := Validate(Draft{Title: "Card", Items: []Item{remoteChapter()}}, lim); len(p) != 1 || p[0].Code != CodeChapterTooManyTracks {
		t.Fatalf("a chapter over the track limit: %v", p)
	}
}
