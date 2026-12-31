package builder

import "testing"

// A piece being copied from a connected service waits like an upload, and counts in
// the several-cards split by its planned length before its audio arrives.
func TestACopiedPieceIsPendingAndCountedUntilItsAudioArrives(t *testing.T) {
	piece := &Copy{Job: "j", Service: 1, Item: "item-17", Piece: "pc-2", Layout: "parts", Seconds: 1800}
	d := Draft{Title: "Book", Items: []Item{{Title: "Chapter 1", Copy: piece}, {Title: "Chapter 2", Tracks: []Track{{Title: "Part 1", Copy: piece}}}}}
	problems := Validate(d, DefaultLimits())
	if len(problems) != 2 || problems[0].Code != CodeAudioPending || problems[1].Code != CodeAudioPending || problems[1].Track != 1 {
		t.Fatal(problems)
	}
	if d.Items[0].Seconds() != 1800 || d.Items[0].Bytes() != 1800*copyBitrate || d.Items[1].Seconds() != 1800 {
		t.Fatal(d.Items[0].Seconds(), d.Items[0].Bytes(), d.Items[1].Seconds())
	}
	d.Items[0].Copy.Bytes = 5000
	if d.Items[0].Bytes() != 5000 {
		t.Fatal(d.Items[0].Bytes())
	}
	d.Items[0].Audio = &AudioRef{SHA256: "s", Format: "mp3", Duration: 1799, FileSize: 7}
	if d.Items[0].Seconds() != 1799 || d.Items[0].Bytes() != 7 || len(Validate(d, DefaultLimits())) != 1 {
		t.Fatal("the audio wins once it arrives", Validate(d, DefaultLimits()))
	}
	both := Draft{Title: "Book", Items: []Item{{Title: "x", Copy: piece, Tracks: []Track{{Title: "y", Audio: d.Items[0].Audio}}}}}
	if p := Validate(both, DefaultLimits()); len(p) != 1 || p[0].Code != CodeSourceAndTracks {
		t.Fatal(p)
	}
}
