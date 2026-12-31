package audiocut

import (
	"bytes"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// These tests run FFmpeg itself and skip where it is not installed (a Windows host); the
// race container has it. Their audio is made by FFmpeg here, offline: a tone, a second of
// silence, a tone.
func ffmpegOrSkip(t *testing.T) *FFmpeg {
	t.Helper()
	f := NewFFmpeg(t.Context(), os.Getenv("FFMPEG_PATH"), 1)
	if f == nil {
		t.Skip("ffmpeg with libmp3lame is not installed here")
	}
	return f
}

func makeFixture(t *testing.T, f *FFmpeg, name, codec string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	err := f.run(t.Context(), io.Discard, "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono:d=1", "-f", "lavfi", "-i", "sine=frequency=660:duration=3",
		"-filter_complex", "[0:a]aformat=sample_rates=44100:channel_layouts=mono[a];[2:a]aformat=sample_rates=44100:channel_layouts=mono[c];[a][1:a][c]concat=n=3:v=0:a=1[o]",
		"-map", "[o]", "-c:a", codec, out)
	if err != nil {
		t.Fatal("could not make the test audio:", err)
	}
	return out
}

func TestFFmpegFindsThePauseAndMakesMP3s(t *testing.T) {
	f := ffmpegOrSkip(t)
	for _, fixture := range []struct{ name, codec string }{{"tone.mp3", "libmp3lame"}, {"tone.m4a", "aac"}} {
		src := makeFixture(t, f, fixture.name, fixture.codec)
		quiet, err := f.QuietNear(t.Context(), src, 3.2, 2)
		if err != nil || math.Abs(quiet-3.5) > 0.4 {
			t.Fatalf("%s: pause at %v (%v), want about 3.5", fixture.name, quiet, err)
		}
		out := filepath.Join(t.TempDir(), "piece.mp3")
		if err := f.MakeMP3(t.Context(), []Input{{Path: src, From: 0, To: quiet}, {Path: src, From: quiet, To: 7}}, out, Encoding{Bitrate: Bitrate}); err != nil {
			t.Fatal(fixture.name, err)
		}
		data, err := os.ReadFile(out)
		// About seven seconds at 192 kbit/s, starting with an MPEG audio frame.
		if err != nil || len(data) < 100_000 || len(data) > 220_000 || data[0] != 0xff || data[1]&0xe0 != 0xe0 {
			t.Fatal(fixture.name, len(data), err)
		}
	}
}

func TestFFmpegFailuresAreShortAndStopWithTheirContext(t *testing.T) {
	f := ffmpegOrSkip(t)
	if err := f.MakeMP3(t.Context(), []Input{{Path: filepath.Join(t.TempDir(), "missing.mp3"), To: 1}}, filepath.Join(t.TempDir(), "x.mp3"), Encoding{Bitrate: Bitrate}); err != ErrFFmpeg {
		t.Fatal(err)
	}
	if err := f.MakeMP3(t.Context(), nil, "x", Encoding{Bitrate: Bitrate}); err != ErrInvalid {
		t.Fatal(err)
	}
}

func TestNoFFmpegIsNil(t *testing.T) {
	if NewFFmpeg(t.Context(), filepath.Join(t.TempDir(), "no-such-ffmpeg"), 1) != nil {
		t.Fatal("a missing program was taken")
	}
}

// The fixture is seven seconds long whatever it is encoded as. Played a quarter faster it is
// 5.6 seconds, and four seconds of it sampled that way are 3.2 seconds of MP3 at 192 kbit/s,
// about 77 kB.
func TestFFmpegReadsALengthAndPlaysFaster(t *testing.T) {
	f := ffmpegOrSkip(t)
	for _, fixture := range []struct{ name, codec string }{{"tone.mp3", "libmp3lame"}, {"tone.m4a", "aac"}} {
		src := makeFixture(t, f, fixture.name, fixture.codec)
		length, err := f.Duration(t.Context(), src)
		if err != nil || math.Abs(length-7) > 0.15 {
			t.Fatalf("%s: length %v (%v), want about 7", fixture.name, length, err)
		}
		out := filepath.Join(t.TempDir(), "fast.mp3")
		if err := f.MakeMP3(t.Context(), []Input{{Path: src, From: 0, To: 3.5}, {Path: src, From: 3.5, To: 7}}, out, Encoding{Bitrate: Bitrate, Tempo: 1.25}); err != nil {
			t.Fatal(fixture.name, err)
		}
		if length, err = f.Duration(t.Context(), out); err != nil || math.Abs(length-5.6) > 0.2 {
			t.Fatalf("%s: a quarter faster is %v long (%v), want about 5.6", fixture.name, length, err)
		}
		var sample bytes.Buffer
		if err := f.Sample(t.Context(), &sample, Input{Path: src, From: 1, To: 5}, Encoding{Bitrate: Bitrate, Tempo: 1.25}); err != nil {
			t.Fatal(fixture.name, err)
		}
		data := sample.Bytes()
		if len(data) < 65_000 || len(data) > 90_000 || data[0] != 0xff || data[1]&0xe0 != 0xe0 {
			t.Fatalf("%s: a sample of %d bytes, want about 77 000 of MP3", fixture.name, len(data))
		}
	}
}

func TestFFmpegRefusesWhatIsNotAudioAndSpeedsItDoesNotOffer(t *testing.T) {
	f := ffmpegOrSkip(t)
	text := filepath.Join(t.TempDir(), "notes.mp3")
	if err := os.WriteFile(text, []byte("these are not the sounds you are looking for"), 0o600); err != nil {
		t.Fatal(err)
	}
	if length, err := f.Duration(t.Context(), text); err != ErrFFmpeg || length != 0 {
		t.Fatal(length, err)
	}
	src := makeFixture(t, f, "tone.mp3", "libmp3lame")
	for _, tempo := range []float64{0.5, 1.3, 2} {
		if err := f.MakeMP3(t.Context(), []Input{{Path: src, To: 7}}, filepath.Join(t.TempDir(), "x.mp3"), Encoding{Bitrate: Bitrate, Tempo: tempo}); err != ErrInvalid {
			t.Fatal(tempo, err)
		}
	}
	if err := f.Sample(t.Context(), io.Discard, Input{Path: src, From: 3, To: 3}, Encoding{Bitrate: Bitrate}); err != ErrInvalid {
		t.Fatal(err)
	}
}

// The length is the last out_time_us of ffmpeg's progress report, however the report is
// split between writes.
func TestProgressTimeKeepsTheLastTime(t *testing.T) {
	var p progressTime
	for _, part := range []string{"frame=1\nout_time_us=5000", "000\nprogress=continue\nout_time_", "us=7005963\nout_time_us=N/A\nprogress=end\n"} {
		if _, err := p.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if !p.ok || p.us != 7005963 {
		t.Fatal(p.ok, p.us)
	}
}
