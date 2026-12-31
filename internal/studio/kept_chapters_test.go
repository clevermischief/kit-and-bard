package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/services"
)

// A book of five minutes with marks at 0:05, 1:05 and 3:20. The chapters cover the whole
// file, so nothing is lost: the first takes the five seconds before its mark, the second
// runs to the third's mark though its own end said two minutes, and the third runs to the
// end of the file. Worked by hand.
func TestABooksMarksCoverTheWholeFile(t *testing.T) {
	marks := []audiocut.Chapter{
		{Number: 1, Title: " One ", Start: 5, Seconds: 60},
		{Number: 2, Title: "Two", Start: 65, Seconds: 55},
		{Number: 3, Title: "Three", Start: 200, Seconds: 500},
	}
	want := []services.Chapter{
		{Number: 1, Title: "One", Start: 0, Seconds: 65},
		{Number: 2, Title: "Two", Start: 65, Seconds: 135},
		{Number: 3, Title: "Three", Start: 200, Seconds: 100},
	}
	if got := bookChapters(marks, 300); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

// Marks that do not make chapters: none, one alone, one at the file's very end beside a
// real one, two under a second apart, and more than a draft holds. Such a file is cut by
// length, as one with no marks is.
func TestMarksThatAreNotChapters(t *testing.T) {
	for name, marks := range map[string][]audiocut.Chapter{
		"none":                  nil,
		"one alone":             {{Title: "All", Start: 0, Seconds: 300}},
		"one at the very end":   {{Title: "All", Start: 0, Seconds: 299.5}, {Title: "End", Start: 299.5, Seconds: 0.5}},
		"two in the same place": {{Title: "A", Start: 10, Seconds: 0.4}, {Title: "B", Start: 10.4, Seconds: 200}},
	} {
		if got := bookChapters(marks, 300); got != nil {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	// A draft holds 500 chapters: a book of 500 ten-second chapters is laid out by them, and
	// one of 501 is not.
	many := make([]audiocut.Chapter, maxCopyPieces+1)
	for i := range many {
		many[i] = audiocut.Chapter{Start: float64(i * 10), Seconds: 10}
	}
	if got := bookChapters(many[:maxCopyPieces], 5000); len(got) != 500 {
		t.Fatal("a book of 500 chapters:", len(got))
	}
	if got := bookChapters(many, 5010); got != nil {
		t.Fatal("a book of 501 chapters:", len(got))
	}
	// The same marks with a third make chapters, so it is the marks above that were refused.
	three := []audiocut.Chapter{{Title: "A", Start: 10, Seconds: 0.4}, {Title: "B", Start: 10.4, Seconds: 100}, {Title: "C", Start: 150, Seconds: 150}}
	want := []services.Chapter{{Number: 1, Title: "A", Start: 0, Seconds: 150}, {Number: 2, Title: "C", Start: 150, Seconds: 150}}
	if got := bookChapters(three, 300); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

// bookFixture is a copy fixture with FFmpeg and one kept book, id 7: ten seconds of AAC
// with three chapter marks, at 0:00, 0:03 and 0:07. It skips where FFmpeg is not installed.
func bookFixture(t *testing.T) (*copyFixture, KeptAudio) {
	t.Helper()
	ffmpeg := audiocut.NewFFmpeg(t.Context(), os.Getenv("FFMPEG_PATH"), 1)
	path, err := exec.LookPath("ffmpeg")
	if ffmpeg == nil || err != nil {
		t.Skip("ffmpeg with libmp3lame is not installed here")
	}
	dir := t.TempDir()
	marks := filepath.Join(dir, "marks.txt")
	text := ";FFMETADATA1\ntitle=Our Book\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=3000\ntitle=Opening Credits\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=3000\nEND=7000\ntitle=Chapter 1\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=7000\nEND=10000\ntitle=Chapter 2\n"
	if err := os.WriteFile(marks, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("ef", 32)
	kept := KeptAudio{Path: filepath.Join(dir, sha), Name: "Our Book.m4b", ContentType: "audio/mp4", SHA256: sha}
	cmd := exec.CommandContext(t.Context(), path, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=10",
		"-i", marks, "-map", "0:a", "-map_metadata", "1", "-map_chapters", "1", "-c:a", "aac", "-f", "ipod", kept.Path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	info, err := os.Stat(kept.Path)
	if err != nil {
		t.Fatal(err)
	}
	kept.Bytes = info.Size()
	f := newCopyFixture(t)
	f.opts.FFmpeg, f.opts.Kept = ffmpeg, fakeKept{files: map[int64]KeptAudio{7: kept}}
	return f, kept
}

// A book with its own chapter marks is laid out by them: three pieces that start at 0:00,
// 0:03 and 0:07 and run for three, four and three seconds, each with its chapter's title.
// As long as fits, the same book is one piece that holds all three. Read from the marks the
// test wrote, not from the code.
func TestAKeptBookIsLaidOutByItsOwnChapters(t *testing.T) {
	f, _ := bookFixture(t)
	plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 100)
	if err != nil || plan.Chapters != 3 || len(plan.Pieces) != 3 {
		t.Fatalf("%+v %v", plan, err)
	}
	checkBookPiece(t, plan.Pieces[0], audiocut.Piece{Number: 1, Title: "Opening Credits", Start: 0, Seconds: 3})
	checkBookPiece(t, plan.Pieces[1], audiocut.Piece{Number: 2, Title: "Chapter 1", Start: 3, Seconds: 4})
	// The last runs to the file's own end, which FFmpeg reads to the frame.
	last := plan.Pieces[2]
	if last.Seconds < 2.9 || last.Seconds > 3.2 {
		t.Fatalf("%+v", last)
	}
	checkBookPiece(t, last, audiocut.Piece{Number: 3, Title: "Chapter 2", Start: 7, Seconds: last.Seconds})
	whole, err := f.PlanKept(t.Context(), 7, audiocut.LayoutWhole, 0, 100)
	if err != nil || whole.Chapters != 3 || len(whole.Pieces) != 1 || !reflect.DeepEqual(whole.Pieces[0].Parts, []int{1, 2, 3}) {
		t.Fatalf("%+v %v", whole, err)
	}
}

// checkBookPiece fails unless a piece is the book's chapter of the wanted number alone, with
// the wanted title, start and length in seconds.
func checkBookPiece(t *testing.T, p, want audiocut.Piece) {
	t.Helper()
	if p.Number != want.Number || p.Title != want.Title || !reflect.DeepEqual(p.Parts, []int{want.Number}) || p.Start != want.Start || p.Seconds != want.Seconds {
		t.Fatalf("piece %d is %+v, want %q from %v for %v", want.Number, p, want.Title, want.Start, want.Seconds)
	}
}

// The pieces are made where the marks are: each chapter's audio is written down as the
// stretch of the file between its marks, and three MP3s go to Yoto.
func TestAKeptBooksChaptersAreMadeWhereItsMarksAre(t *testing.T) {
	f, kept := bookFixture(t)
	plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 100)
	if err != nil || len(plan.Pieces) != 3 {
		t.Fatalf("%+v %v", plan, err)
	}
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Media: 7, Layout: audiocut.LayoutParts, Pieces: []string{plan.Pieces[0].ID, plan.Pieces[1].ID, plan.Pieces[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	job = f.settled(t, job.ID)
	for i, want := range [][2]float64{{0, 3}, {3, 7}, {7, 10}} {
		p := job.Pieces[i]
		if p.State != PieceReady || p.From != want[0] || p.To < want[1]-0.1 || p.To > want[1]+0.2 {
			t.Fatalf("piece %d is %+v, want %v", i+1, p, want)
		}
	}
	checkKeptPuts(t, f, 3, 40_000, 130_000)
	checkMade(t, f, kept, job.Pieces, 100)
}
