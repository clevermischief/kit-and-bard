package audiocut

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// bookMarks is what FFmpeg prints for a ten-second book with three chapters, as it printed
// it here: tags first, then a section for each chapter in milliseconds, with
// "=" and ";" in a title behind a backslash.
const bookMarks = `;FFMETADATA1
major_brand=M4A 
title=Our Book
encoder=Lavf62.3.100
[CHAPTER]
TIMEBASE=1/1000
START=0
END=3000
title=Opening Credits
[CHAPTER]
TIMEBASE=1/1000
START=3000
END=7000
title=Chapter 1: The Storm \= A Beginning\; really
[CHAPTER]
TIMEBASE=1/1000
START=7000
END=10000
title=Chapter 2
`

// The three chapters, read by eye from the text above: credits for three seconds, a chapter
// of four and a chapter of three. The book's own title is not a chapter's.
func TestChapterMarksAreReadFromFFmpegsText(t *testing.T) {
	want := []Chapter{
		{Number: 1, Title: "Opening Credits", Start: 0, Seconds: 3},
		{Number: 2, Title: "Chapter 1: The Storm = A Beginning; really", Start: 3, Seconds: 4},
		{Number: 3, Title: "Chapter 2", Start: 7, Seconds: 3},
	}
	if got := parseChapters([]byte(bookMarks)); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := parseChapters([]byte(";FFMETADATA1\ntitle=A Song\nencoder=Lavf\n")); len(got) != 0 {
		t.Fatalf("a file with no marks has chapters: %+v", got)
	}
}

// Marks as other programs write them. Each answer is worked by hand:
//   - samples at 44,100 a second: 441,000 to 882,000 is ten seconds to twenty;
//   - no time base means FFmpeg's own, a thousand-millionth of a second;
//   - sections out of order come back in order of their start, numbered again;
//   - a section that does not say where it ends, or ends before it starts, is left out;
//   - another section's title is not the chapter's, and a comment is not read;
//   - a title on two lines is one title.
func TestChapterMarksInOtherForms(t *testing.T) {
	text := "[CHAPTER]\nTIMEBASE=1/44100\nSTART=441000\nEND=882000\ntitle=Second\n" +
		"[CHAPTER]\nSTART=0\nEND=10000000000\ntitle=First\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=50000\ntitle=No end\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=50000\nEND=40000\ntitle=Backwards\n" +
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=20000\nEND=30500\n;title=A comment\ntitle=A long\\\ntitle\n" +
		"[STREAM]\ntitle=The stream\n"
	want := []Chapter{
		{Number: 1, Title: "First", Start: 0, Seconds: 10},
		{Number: 2, Title: "Second", Start: 10, Seconds: 10},
		{Number: 3, Title: "A long title", Start: 20, Seconds: 10.5},
	}
	got := parseChapters([]byte(text))
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i].Number != want[i].Number || got[i].Title != want[i].Title || !near(got[i].Start, want[i].Start) || !near(got[i].Seconds, want[i].Seconds) {
			t.Fatalf("chapter %d is %+v, want %+v", i+1, got[i], want[i])
		}
	}
}

func near(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }

// A file cannot fill memory with marks or with one title: at most 2,000 chapters are read,
// and a title keeps its first 400 bytes as valid text.
func TestChapterMarksAreBounded(t *testing.T) {
	var text strings.Builder
	for i := range 2100 {
		text.WriteString("[CHAPTER]\nTIMEBASE=1/1\nSTART=" + strconv.Itoa(i) + "\nEND=" + strconv.Itoa(i+1) + "\ntitle=" + strings.Repeat("é", 300) + "\n")
	}
	got := parseChapters([]byte(text.String()))
	if len(got) != 2000 {
		t.Fatal(len(got))
	}
	if title := got[0].Title; len(title) != 400 || title != strings.Repeat("é", 200) {
		t.Fatalf("a title of %d bytes: %q", len(title), title)
	}
}

// FFmpeg itself reads the marks of a book it wrote, and a file with none has none. Skips
// where FFmpeg is not installed.
func TestFFmpegReadsABooksChapterMarks(t *testing.T) {
	f := ffmpegOrSkip(t)
	dir := t.TempDir()
	marks := filepath.Join(dir, "marks.txt")
	if err := os.WriteFile(marks, []byte(bookMarks), 0o600); err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(dir, "book.m4b")
	err := f.run(t.Context(), io.Discard, "-hide_banner", "-nostdin", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=10",
		"-i", marks, "-map", "0:a", "-map_metadata", "1", "-map_chapters", "1", "-c:a", "aac", book)
	if err != nil {
		t.Fatal("could not make the test book:", err)
	}
	got, err := f.Chapters(t.Context(), book)
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for i, want := range []Chapter{{Title: "Opening Credits", Start: 0, Seconds: 3}, {Title: "Chapter 1: The Storm = A Beginning; really", Start: 3, Seconds: 4}, {Title: "Chapter 2", Start: 7, Seconds: 3}} {
		if got[i].Number != i+1 || got[i].Title != want.Title || !near(got[i].Start, want.Start) || !near(got[i].Seconds, want.Seconds) {
			t.Fatalf("chapter %d is %+v, want %+v", i+1, got[i], want)
		}
	}
	plain := makeFixture(t, f, "plain.mp3", "libmp3lame")
	if got, err := f.Chapters(t.Context(), plain); err != nil || len(got) != 0 {
		t.Fatal("a file with no marks:", got, err)
	}
	notAudio := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notAudio, []byte("not audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Chapters(t.Context(), notAudio); err == nil || got != nil {
		t.Fatal("a file that is not audio has marks:", got, err)
	}
}
