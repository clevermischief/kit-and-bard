package studio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
)

// fakeKept is Studio files with the files it is given, by id.
type fakeKept struct {
	files map[int64]KeptAudio
	off   bool // the parent turned keeping off
}

func (k fakeKept) Keeping(context.Context) bool { return !k.off }

func (k fakeKept) KeptAudio(_ context.Context, id int64) (KeptAudio, error) {
	file, ok := k.files[id]
	if !ok {
		return KeptAudio{}, ErrKeptGone
	}
	return file, nil
}

// keptFixture is a copy fixture with FFmpeg and one kept file, id 7: nine seconds of AAC, a
// tone, a second of silence and a tone. It skips where FFmpeg is not installed.
func keptFixture(t *testing.T) (*copyFixture, KeptAudio) {
	t.Helper()
	ffmpeg := audiocut.NewFFmpeg(t.Context(), os.Getenv("FFMPEG_PATH"), 1)
	path, err := exec.LookPath("ffmpeg")
	if ffmpeg == nil || err != nil {
		t.Skip("ffmpeg with libmp3lame is not installed here")
	}
	data := chunkFixture(t, path)
	kept := KeptAudio{Path: filepath.Join(t.TempDir(), strings.Repeat("ab", 32)), Name: "Our Book.m4a", ContentType: "audio/mp4", Bytes: int64(len(data)), SHA256: strings.Repeat("ab", 32)}
	if err := os.WriteFile(kept.Path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newCopyFixture(t)
	f.opts.FFmpeg, f.opts.Kept = ffmpeg, fakeKept{files: map[int64]KeptAudio{7: kept, 8: {Path: filepath.Join(t.TempDir(), "gone"), Name: "gone.mp3", ContentType: "audio/mpeg", Bytes: 9, SHA256: strings.Repeat("cd", 32)}}}
	return f, kept
}

// Nine seconds cut into chapters of about four seconds of listening, a quarter faster: two
// pieces of 4.5 s of the file, which meet at the pause and each play for 3.6 s. At
// 192 kbit/s that is about 86 kB a piece; as recorded it would be 108 kB. The kept file is
// read where it lies and is as it was afterwards. Worked by hand.
func TestAKeptFileIsCutAtItsPauseAndPlayedFaster(t *testing.T) {
	f, kept := keptFixture(t)
	before, _ := os.ReadFile(kept.Path)
	plan := fasterPlan(t, f)
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Media: 7, Tempo: 125, Layout: audiocut.LayoutChunks, Target: 4, Pieces: []string{plan.Pieces[0].ID, plan.Pieces[1].ID}})
	if err != nil || job.Media != 7 {
		t.Fatal(job, err)
	}
	job = f.settled(t, job.ID)
	meetAtThePause(t, job.Pieces)
	checkKeptPuts(t, f, 2, 70_000, 100_000)
	after, err := os.ReadFile(kept.Path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("the kept file changed or went:", err)
	}
	if len(f.store.copied) != 0 || len(spoolFiles(t, f.spool)) != 0 || f.files.opens != 0 {
		t.Fatal("a kept file's pieces were recorded, spooled or fetched:", f.store.copied, spoolFiles(t, f.spool), f.files.opens)
	}
	checkMade(t, f, kept, job.Pieces, 125)
}

// checkMade fails unless each piece is written down under Yoto's reference for it: the file
// by its own hash, the stretch as it was really cut, and the speed.
func checkMade(t *testing.T, f *copyFixture, kept KeptAudio, pieces []CopyPiece, tempo int) {
	t.Helper()
	for _, piece := range pieces {
		got, ok, err := f.store.MadeByAudio(t.Context(), piece.Audio.SHA256)
		want := Made{Audio: piece.Audio.SHA256, Source: kept.SHA256, Name: kept.Name, Start: piece.From, End: piece.To, Tempo: tempo, MadeAt: got.MadeAt}
		if err != nil || !ok || got != want || got.MadeAt.IsZero() {
			t.Fatalf("what piece %d was made from: %+v, want %+v (%v)", piece.Number, got, want, err)
		}
	}
	if len(f.store.made) != len(pieces) {
		t.Fatal(f.store.made)
	}
}

// meetAtThePause fails unless both pieces are ready, named after the file, and meet where
// the audio is quiet: between the fourth and the fifth second.
func meetAtThePause(t *testing.T, pieces []CopyPiece) {
	t.Helper()
	first, second := pieces[0], pieces[1]
	if first.State != PieceReady || second.State != PieceReady || first.Title != "Our Book (1)" || second.Title != "Our Book (2)" {
		t.Fatalf("%+v", pieces)
	}
	if first.From != 0 || first.To != second.From || first.To < 4 || first.To > 5 || second.To < 8.9 {
		t.Fatalf("the pieces do not meet at the pause: %+v", pieces)
	}
}

// fasterPlan lays file 7 out in chapters of about four seconds a quarter faster, and fails
// unless that is two pieces of 4.5 s of the file, counted at about 86 kB each.
func fasterPlan(t *testing.T, f *copyFixture) KeptPlan {
	t.Helper()
	plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutChunks, 4, 125)
	if err != nil || plan.Name != "Our Book.m4a" || plan.Seconds < 8.9 || plan.Seconds > 9.1 || plan.Tempo != 125 || len(plan.Pieces) != 2 {
		t.Fatalf("%+v %v", plan, err)
	}
	for _, p := range plan.Pieces {
		if p.Seconds < 4.4 || p.Seconds > 4.6 || p.Bytes < 84_000 || p.Bytes > 89_000 || p.Whole {
			t.Fatalf("%+v", p)
		}
	}
	return plan
}

// checkKeptPuts fails unless n pieces went to Yoto as MP3, each of a size between the two.
func checkKeptPuts(t *testing.T, f *copyFixture, n int, least, most int64) {
	t.Helper()
	f.putter.mu.Lock()
	defer f.putter.mu.Unlock()
	if len(f.putter.puts) != n {
		t.Fatal(f.putter.puts)
	}
	for _, put := range f.putter.puts {
		fields := strings.Fields(put)
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || fields[1] != "audio/mpeg" || size < least || size > most {
			t.Fatalf("a piece went as %q, want MP3 of %d to %d bytes", put, least, most)
		}
	}
}

// As recorded and whole, nine seconds of AAC is one MP3 of about 216 kB: converted, since
// Yoto's track takes it, but not cut and not faster.
func TestAKeptFileThatOnlyNeedsConvertingIsOnePiece(t *testing.T) {
	f, kept := keptFixture(t)
	plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 0)
	if err != nil || len(plan.Pieces) != 1 || plan.Tempo != 100 {
		t.Fatalf("%+v %v", plan, err)
	}
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Media: 7, Layout: audiocut.LayoutParts, Pieces: []string{plan.Pieces[0].ID}})
	if err != nil {
		t.Fatal(err)
	}
	job = f.settled(t, job.ID)
	if job.Pieces[0].State != PieceReady || job.Pieces[0].Title != "Our Book" || job.Pieces[0].From != 0 || job.Pieces[0].To < 8.9 {
		t.Fatalf("%+v", job.Pieces)
	}
	checkKeptPuts(t, f, 1, 200_000, 230_000)
	checkMade(t, f, kept, job.Pieces, 100) // as recorded is written down as speed 100
}

// A sample is twenty seconds of listening or the rest of the file: all nine seconds here,
// which a quarter faster is 7.2 s, a fifth less MP3 than as recorded.
func TestASampleSoundsAsThePieceWould(t *testing.T) {
	f, _ := keptFixture(t)
	recorded, err := f.SampleKept(t.Context(), 7, 0, 100)
	if err != nil || len(recorded) < 200_000 || len(recorded) > 230_000 || recorded[0] != 0xff {
		t.Fatal(len(recorded), err)
	}
	fast, err := f.SampleKept(t.Context(), 7, 0, 125)
	if err != nil || len(fast) < 160_000 || len(fast) > 185_000 {
		t.Fatal(len(fast), err)
	}
	// A place past the end plays the file's last second, not nothing.
	if end, err := f.SampleKept(t.Context(), 7, 500, 100); err != nil || len(end) < 15_000 || len(end) > 40_000 {
		t.Fatal(len(end), err)
	}
	for _, tempo := range []int{95, 103, 130} {
		if _, err := f.SampleKept(t.Context(), 7, 0, tempo); !errors.Is(err, ErrInvalid) {
			t.Fatal(tempo, err)
		}
	}
}

func TestAKeptFileThatIsGoneOrNotAudioSaysSo(t *testing.T) {
	f, _ := keptFixture(t)
	if _, err := f.PlanKept(t.Context(), 9, audiocut.LayoutParts, 0, 0); !errors.Is(err, ErrKeptGone) {
		t.Fatal(err)
	}
	// File 8 is listed but is not on disk: FFmpeg reads no audio from it.
	if _, err := f.PlanKept(t.Context(), 8, audiocut.LayoutParts, 0, 0); !errors.Is(err, ErrNotAudio) {
		t.Fatal(err)
	}
	if _, err := f.SampleKept(t.Context(), 9, 0, 100); !errors.Is(err, ErrKeptGone) {
		t.Fatal(err)
	}
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Media: 9, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if job = f.settled(t, job.ID); job.Pieces[0].State != PieceFailed || job.Pieces[0].Error != FailKeptGone {
		t.Fatalf("%+v", job.Pieces)
	}
	job, err = f.StartCopy(CopyRequest{Media: 8, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if job = f.settled(t, job.ID); job.Pieces[0].State != PieceFailed || job.Pieces[0].Error != FailNotAudio {
		t.Fatalf("%+v", job.Pieces)
	}
}

// Studio files may give a deleted file's number to the next file added. A piece is of the
// file it was laid out from: other content under the same number (here the same nine
// seconds under another hash) is not cut in its place, and nothing goes to Yoto.
func TestAnotherFileUnderTheSameNumberIsNotCut(t *testing.T) {
	f, kept := keptFixture(t)
	plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 0)
	if err != nil || len(plan.Pieces) != 1 {
		t.Fatalf("%+v %v", plan, err)
	}
	other := kept
	other.SHA256 = strings.Repeat("ef", 32)
	f.opts.Kept = fakeKept{files: map[int64]KeptAudio{7: other}}
	again, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 0)
	if err != nil || len(again.Pieces) != 1 || again.Pieces[0].ID == plan.Pieces[0].ID {
		t.Fatalf("the other file's piece has the first file's id: %+v %v", again, err)
	}
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Media: 7, Layout: audiocut.LayoutParts, Pieces: []string{plan.Pieces[0].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if job = f.settled(t, job.ID); job.Pieces[0].State != PieceFailed || job.Pieces[0].Error != FailKeptGone {
		t.Fatalf("%+v", job.Pieces)
	}
	checkKeptPuts(t, f, 0, 0, 0)
	if len(f.store.made) != 0 {
		t.Fatal(f.store.made)
	}
}

func TestKeptRequestsAreChecked(t *testing.T) {
	f, _ := keptFixture(t)
	for _, req := range []CopyRequest{
		{Media: 7, Service: 1, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Media: 7, Item: "item-17", Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Media: -1, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Media: 7, Tempo: 130, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Media: 7, Tempo: 103, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Media: 7, Tempo: 90, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Service: 1, Item: "item-17", Tempo: 110, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
	} {
		if _, err := f.StartCopy(req); !errors.Is(err, ErrInvalid) {
			t.Fatal(req, err)
		}
	}
	if _, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 130); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	// With keeping turned off in Settings a new file is not offered, since it has nowhere to
	// be kept, but a file kept before is still laid out and cut.
	off := f.opts.Kept.(fakeKept)
	off.off = true
	f.opts.Kept = off
	if !f.Fitting() || f.FitOffered(t.Context()) {
		t.Fatal("keeping is off:", f.Fitting(), f.FitOffered(t.Context()))
	}
	if plan, err := f.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 0); err != nil || len(plan.Pieces) != 1 {
		t.Fatal(plan, err)
	}
	// A server with no Studio files or no FFmpeg does not offer it, and says so.
	plain := newCopyFixture(t)
	if plain.Fitting() || plain.FitOffered(t.Context()) {
		t.Fatal(plain.Fitting(), plain.FitOffered(t.Context()))
	}
	if _, err := plain.StartCopy(CopyRequest{Media: 7, Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}}); !errors.Is(err, ErrNoFit) {
		t.Fatal(err)
	}
	if _, err := plain.PlanKept(t.Context(), 7, audiocut.LayoutParts, 0, 0); !errors.Is(err, ErrNoFit) {
		t.Fatal(err)
	}
	if _, err := plain.SampleKept(t.Context(), 7, 0, 100); !errors.Is(err, ErrNoFit) {
		t.Fatal(err)
	}
}

// A draft's place holder for a kept file's piece says which file, which stretch and what
// speed, and nothing a service's would; the two kinds do not mix.
func TestADraftRecordsWhatAKeptPieceWasMadeFrom(t *testing.T) {
	kept := builder.Copy{Job: "job", Piece: "pc-1", Layout: audiocut.LayoutParts, Seconds: 3200, Media: 7, Name: "Our Book.m4a", From: 0, To: 4000, Tempo: 125}
	service := builder.Copy{Job: "job", Service: 1, Item: "item-17", Piece: "pc-1", Layout: audiocut.LayoutParts, Seconds: 3200}
	deleted := kept // the file has since been deleted from Studio files
	deleted.Media = 0
	if !boundedCopy(&kept) || !boundedCopy(&service) || !boundedCopy(nil) || !boundedCopy(&deleted) {
		t.Fatal("a place holder within bounds was refused")
	}
	for name, change := range map[string]func(c *builder.Copy){
		"a service beside the kept file": func(c *builder.Copy) { c.Service = 1 },
		"a speed that is not offered":    func(c *builder.Copy) { c.Tempo = 300 },
		"a stretch that ends first":      func(c *builder.Copy) { c.From, c.To = 50, 10 },
		"a name without end":             func(c *builder.Copy) { c.Name = strings.Repeat("n", 2000) },
		"a kept file below one":          func(c *builder.Copy) { c.Media = -3 },
		"a kept file on a service piece": func(c *builder.Copy) { c.Item = "item-17" },
	} {
		c := kept
		if change(&c); boundedCopy(&c) {
			t.Fatal("accepted:", name)
		}
	}
	for name, change := range map[string]func(c *builder.Copy){
		"a speed on a service's piece":   func(c *builder.Copy) { c.Tempo = 110 },
		"a stretch on a service's piece": func(c *builder.Copy) { c.To = 10 },
		"a name on a service's piece":    func(c *builder.Copy) { c.Name = "x" },
		"a kept file on a service's own": func(c *builder.Copy) { c.Media = 7 },
	} {
		c := service
		if change(&c); boundedCopy(&c) {
			t.Fatal("accepted:", name)
		}
	}
}
