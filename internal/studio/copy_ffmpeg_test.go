package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kitandbard/internal/audiocut"
)

// chunkFixture is nine seconds of AAC: a tone, a second of silence, a tone.
func chunkFixture(t *testing.T, path string) []byte {
	t.Helper()
	src := filepath.Join(t.TempDir(), "book.m4a")
	cmd := exec.CommandContext(t.Context(), path, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=4", "-f", "lavfi",
		"-i", "anullsrc=r=44100:cl=mono:d=1", "-f", "lavfi", "-i", "sine=frequency=660:duration=4", "-filter_complex",
		"[0:a]aformat=sample_rates=44100:channel_layouts=mono[a];[2:a]aformat=sample_rates=44100:channel_layouts=mono[c];[a][1:a][c]concat=n=3:v=0:a=1[o]",
		"-map", "[o]", "-c:a", "aac", src)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A chunked copy cuts one original with FFmpeg into MP3 pieces at its pauses. It
// skips where FFmpeg is not installed; the audio is made by FFmpeg here, offline.
func TestChunksAreCutAndConvertedByFFmpeg(t *testing.T) {
	ffmpeg := audiocut.NewFFmpeg(t.Context(), os.Getenv("FFMPEG_PATH"), 1)
	path, err := exec.LookPath("ffmpeg")
	if ffmpeg == nil || err != nil {
		t.Skip("ffmpeg with libmp3lame is not installed here")
	}
	data := chunkFixture(t, path)
	f := newCopyFixture(t)
	f.opts.FFmpeg = ffmpeg
	f.files.files = f.files.files[:1]
	f.files.files[0].ContentType, f.files.files[0].Size, f.files.files[0].Seconds = "audio/mp4", int64(len(data)), 9
	f.files.data["f1"] = data
	plan, err := f.Plan(t.Context(), 1, "item-17", audiocut.LayoutChunks, 5)
	if err != nil || len(plan.Pieces) != 2 {
		t.Fatal(plan, err)
	}
	go f.Run(t.Context())
	job, err := f.StartCopy(CopyRequest{Service: 1, Item: "item-17", Layout: audiocut.LayoutChunks, Target: 5, Pieces: []string{plan.Pieces[0].ID, plan.Pieces[1].ID}})
	if err != nil {
		t.Fatal(err)
	}
	job = f.settled(t, job.ID)
	for _, p := range job.Pieces {
		if p.State != PieceReady {
			t.Fatal(p)
		}
	}
	checkCut(t, f)
}

// checkCut fails unless the two pieces meet at the pause, about 4.5 s in, the original was
// fetched once and left the spool, and each piece went as MP3.
func checkCut(t *testing.T, f *copyFixture) {
	t.Helper()
	first, second := f.store.copied[0], f.store.copied[1]
	if first.Start > second.Start {
		first, second = second, first
	}
	if first.End != second.Start || first.End < 4 || first.End > 5 || f.files.opens != 1 || len(spoolFiles(t, f.spool)) != 0 {
		t.Fatal(f.store.copied, f.files.opens, spoolFiles(t, f.spool))
	}
	for _, put := range f.putter.puts {
		if !strings.Contains(put, " audio/mpeg ") {
			t.Fatal("a piece did not go as MP3:", put)
		}
	}
}
