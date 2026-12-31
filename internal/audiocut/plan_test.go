package audiocut

import (
	"testing"
)

var limits = Limits{TrackSeconds: 3600, TrackBytes: 100 << 20}

// The contract's example: two MP3 originals, three chapters, chapter 2 an hour long.
var (
	example = []File{{ID: "f1", ContentType: MP3, Size: 28985600, Seconds: 1811.6, ETag: `"e1"`},
		{ID: "f2", ContentType: MP3, Size: 57600000, Seconds: 3600, Start: 1811.6, ETag: `"e2"`}}
	exampleChapters = []Chapter{{Number: 1, Title: "Opening Credits", Seconds: 11.6}, {Number: 2, Title: "Chapter 1", Start: 11.6, Seconds: 1800},
		{Number: 3, Title: "Chapter 2", Start: 1811.6, Seconds: 3600}}
)

func plan(t *testing.T, r Request) []Piece {
	t.Helper()
	r.Limits = limits
	pieces, err := Plan(r)
	if err != nil {
		t.Fatal(err)
	}
	return pieces
}

func TestOneChapterEachCutsWithinOriginalsAndPassesWholeMP3sOn(t *testing.T) {
	pieces := plan(t, Request{Files: example, Chapters: exampleChapters, Layout: LayoutParts, Target: 0, FFmpeg: true})
	if len(pieces) != 3 {
		t.Fatalf("%+v", pieces)
	}
	credits, chapter2 := pieces[0], pieces[2]
	if credits.Whole || credits.Segments[0] != (Segment{File: "f1", From: 0, To: 11.6}) || credits.Title != "Opening Credits" {
		t.Fatalf("%+v", credits)
	}
	if !chapter2.Whole || chapter2.Bytes != 57600000 || chapter2.Parts[0] != 3 || chapter2.Segments[0] != (Segment{File: "f2", From: 0, To: 3600}) {
		t.Fatalf("an hour-long MP3 original that fits a track goes as it is: %+v", chapter2)
	}
	again := plan(t, Request{Files: example, Chapters: exampleChapters, Layout: LayoutParts, Target: 0, FFmpeg: true})
	if again[1].ID != pieces[1].ID || again[1].ETag != pieces[1].ETag {
		t.Fatal("the same title and layout give the same pieces")
	}
	changed := append([]File(nil), example...)
	changed[0].ETag = `"new"`
	if other := plan(t, Request{Files: changed, Chapters: exampleChapters, Layout: LayoutParts, Target: 0, FFmpeg: true}); other[1].ID != pieces[1].ID || other[1].ETag == pieces[1].ETag {
		t.Fatal("a changed original keeps the piece's id and changes its tag")
	}
}

func TestALongChapterIsCutEvenlyWithQuietCuts(t *testing.T) {
	book := []File{{ID: "f1", ContentType: "audio/mp4", Size: 200 << 20, Seconds: 9000, ETag: `"m"`}}
	pieces := plan(t, Request{Files: book, Chapters: []Chapter{{Number: 1, Title: "All of it", Seconds: 9000}}, Layout: LayoutParts, FFmpeg: true})
	if len(pieces) != 3 || pieces[0].OfPart != [2]int{1, 3} || pieces[1].Seconds != 3000 || pieces[0].QuietFrom || !pieces[0].QuietTo || !pieces[1].QuietFrom || pieces[2].QuietTo {
		t.Fatalf("%+v", pieces)
	}
	for _, p := range pieces {
		if p.Whole || p.Seconds > limits.TrackSeconds || p.Bytes > limits.TrackBytes {
			t.Fatalf("%+v", p)
		}
	}
}

func TestWholeGroupsChaptersIntoTheLongestTracksAndJoinsAcrossOriginals(t *testing.T) {
	files := []File{{ID: "a", ContentType: MP3, Size: 1 << 20, Seconds: 600, ETag: `"a"`}, {ID: "b", ContentType: MP3, Size: 1 << 20, Seconds: 600, Start: 600, ETag: `"b"`}}
	pieces := plan(t, Request{Files: files, Chapters: nil, Layout: LayoutWhole, Target: 0, FFmpeg: true})
	if len(pieces) != 1 || len(pieces[0].Segments) != 2 || pieces[0].Whole || len(pieces[0].Parts) != 2 {
		t.Fatalf("two short originals join into one track: %+v", pieces)
	}
	long := plan(t, Request{Files: example, Chapters: exampleChapters, Layout: LayoutWhole, Target: 0, FFmpeg: true})
	if len(long) != 2 || long[0].Seconds != 1811.6 || long[1].Seconds != 3600 {
		t.Fatalf("cut between chapters: %+v", long)
	}
}

func TestChunksGroupChaptersJoinCreditsAndCutLongOnes(t *testing.T) {
	pieces := plan(t, Request{Files: example, Chapters: exampleChapters, Layout: LayoutChunks, Target: 1200, FFmpeg: true})
	// Credits join chapter 1 (too short to stand), chapter 1 alone is 30 minutes, chapter 2
	// is cut in three of 20 minutes.
	if len(pieces) != 4 || len(pieces[0].Parts) != 2 || pieces[1].OfPart != [2]int{1, 3} || pieces[3].OfPart != [2]int{3, 3} {
		t.Fatalf("%+v", pieces)
	}
}

func TestWithoutFFmpegOnlyMP3OriginalsThatFitGo(t *testing.T) {
	pieces := plan(t, Request{Files: example, Chapters: exampleChapters, Layout: LayoutChunks, Target: 1200, FFmpeg: false})
	if len(pieces) != 2 || !pieces[0].Whole || !pieces[1].Whole || len(pieces[0].Parts) != 2 || pieces[1].Title != "Chapter 2" {
		t.Fatalf("%+v", pieces)
	}
	for _, files := range [][]File{{{ID: "m", ContentType: "audio/mp4", Size: 10, Seconds: 10, ETag: `"m"`}}, {{ID: "l", ContentType: MP3, Size: 10, Seconds: 4000, ETag: `"l"`}}} {
		if _, err := Plan(Request{Files: files, Layout: LayoutParts, Limits: limits}); err != ErrNeedsFFmpeg {
			t.Fatal(files, err)
		}
	}
	for _, bad := range []struct {
		layout string
		target float64
	}{{LayoutChunks, 0}, {LayoutParts, 600}, {"single", 0}} {
		if _, err := Plan(Request{Files: example, Layout: bad.layout, Target: bad.target, Limits: limits, FFmpeg: true}); err != ErrInvalid {
			t.Fatal(bad, err)
		}
	}
}

func TestNearestPauseReadsSilencedetect(t *testing.T) {
	report := "lavfi.silence_start=1.5\nlavfi.silence_end=2.5\n[silencedetect] silence_start: 30\n[silencedetect] silence_end: 31 | silence_duration: 1\n"
	if got := nearestPause(report, 100, 129); got != 130.5 {
		t.Fatal(got)
	}
	if got := nearestPause("", 100, 129); got != 129 {
		t.Fatal("no pause keeps the time", got)
	}
}

// A book of 3 h 20 min in one file, played a quarter faster, is 2 h 40 min of listening: three
// tracks of 53 min 20 s where the book as recorded needs four of 50 minutes. Worked by hand.
func TestAFasterBookNeedsFewerTracks(t *testing.T) {
	book := []File{{ID: "kept", ContentType: "audio/mp4", Size: 96 << 20, Seconds: 12000, ETag: `"a"`}}
	lim := Limits{TrackSeconds: 3600, TrackBytes: 100 << 20}
	recorded, err := Plan(Request{Files: book, Layout: LayoutParts, Limits: lim, FFmpeg: true})
	if err != nil || len(recorded) != 4 || recorded[0].Seconds != 3000 || recorded[0].Bytes != 3000*24000 {
		t.Fatal(recorded, err)
	}
	fast, err := Plan(Request{Files: book, Layout: LayoutParts, Limits: lim, FFmpeg: true, Tempo: 1.25})
	if err != nil || len(fast) != 3 {
		t.Fatal(fast, err)
	}
	for i, p := range fast {
		// 4000 s of the file each, which play for 3200 s and are counted at that length.
		if p.Seconds != 4000 || p.Start != float64(i)*4000 || p.Bytes != 3200*24000 || p.Whole || p.ID == recorded[i].ID {
			t.Fatalf("piece %d: %+v", i+1, p)
		}
	}
}

// The same book a quarter faster in chapters of at most half an hour of listening: 2 h 40 min
// is six of 26 min 40 s, each 33 min 20 s of the file.
func TestAFasterBookInChaptersOfHalfAnHour(t *testing.T) {
	book := []File{{ID: "kept", ContentType: "audio/mp4", Size: 96 << 20, Seconds: 12000, ETag: `"a"`}}
	lim := Limits{TrackSeconds: 3600, TrackBytes: 100 << 20}
	chunks, err := Plan(Request{Files: book, Layout: LayoutChunks, Target: 1800, Limits: lim, FFmpeg: true, Tempo: 1.25})
	if err != nil || len(chunks) != 6 || chunks[0].Seconds != 2000 || chunks[5].Start != 10000 {
		t.Fatal(chunks, err)
	}
}

// As recorded, a piece keeps the id it always had, so pieces copied before are found again;
// an MP3 that fits goes as it is, and not once it is played faster.
func TestSpeedLeavesAPieceAsRecordedAlone(t *testing.T) {
	song := []File{{ID: "kept", ContentType: MP3, Size: 4 << 20, Seconds: 200, ETag: `"a"`}}
	lim := Limits{TrackSeconds: 3600, TrackBytes: 100 << 20}
	plain, err := Plan(Request{Files: song, Layout: LayoutParts, Limits: lim, FFmpeg: true})
	same, err2 := Plan(Request{Files: song, Layout: LayoutParts, Limits: lim, FFmpeg: true, Tempo: 1})
	if err != nil || err2 != nil || len(plain) != 1 || !plain[0].Whole || plain[0].ID != same[0].ID || plain[0].ETag != same[0].ETag || !same[0].Whole {
		t.Fatal(plain, same, err, err2)
	}
	fast, err := Plan(Request{Files: song, Layout: LayoutParts, Limits: lim, FFmpeg: true, Tempo: 1.1})
	if err != nil || len(fast) != 1 || fast[0].Whole || fast[0].ID == plain[0].ID || fast[0].ETag == plain[0].ETag {
		t.Fatal(fast, err)
	}
}

// Only speeds from as recorded to a quarter faster are planned, and a faster piece only
// where FFmpeg is there to make it.
func TestSpeedsThatAreNotOfferedAreRefused(t *testing.T) {
	song := []File{{ID: "kept", ContentType: MP3, Size: 4 << 20, Seconds: 200, ETag: `"a"`}}
	lim := Limits{TrackSeconds: 3600, TrackBytes: 100 << 20}
	for name, c := range map[string]struct {
		tempo  float64
		ffmpeg bool
		want   error
	}{
		"half as fast again":       {1.5, true, ErrInvalid},
		"just over a quarter":      {1.26, true, ErrInvalid},
		"slower than recorded":     {0.9, true, ErrInvalid},
		"faster without FFmpeg":    {1.1, false, ErrNeedsFFmpeg},
		"a quarter faster":         {1.25, true, nil},
		"as recorded, no FFmpeg":   {1, false, nil},
		"no speed said, no FFmpeg": {0, false, nil},
	} {
		if _, err := Plan(Request{Files: song, Layout: LayoutParts, Limits: lim, FFmpeg: c.ffmpeg, Tempo: c.tempo}); err != c.want {
			t.Fatalf("%s: %v, want %v", name, err, c.want)
		}
	}
}
