package audiocut

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// FFmpeg runs the ffmpeg program as a child process: never linked, so the server
// stays a static Go program. Each run is bounded in time, stopped with its context, and at
// most slots run at once, so a small computer is not swamped. What ffmpeg writes on its
// error output stays here: a failure is one short error.
type FFmpeg struct {
	path    string
	timeout time.Duration
	slots   chan struct{}
	light   chan struct{} // one reading of a file's length at a time, beside the slots
}

// ErrFFmpeg is a run of ffmpeg that did not work. It carries nothing ffmpeg said.
var ErrFFmpeg = errors.New("ffmpeg failed")

const (
	runTimeout = 20 * time.Minute // one piece of an hour on a Raspberry Pi
	maxStderr  = 64 << 10
	quietMin   = 0.4 // seconds of silence that count as a pause
	quietLevel = "-35dB"
)

// NewFFmpeg finds the program at path, or on PATH when path is a bare name, and checks that
// it runs and has the MP3 encoder. It answers nil when there is none: copying then takes
// only MP3 originals that fit a track as they are.
func NewFFmpeg(ctx context.Context, path string, slots int) *FFmpeg {
	if path == "" {
		path = "ffmpeg"
	}
	found, err := exec.LookPath(path)
	if err != nil {
		return nil
	}
	f := &FFmpeg{path: found, timeout: runTimeout, slots: make(chan struct{}, max(1, slots)), light: make(chan struct{}, 1)}
	var out bytes.Buffer
	if err := f.run(ctx, &out, "-hide_banner", "-encoders"); err != nil || !strings.Contains(out.String(), "libmp3lame") {
		return nil
	}
	return f
}

// run runs ffmpeg with args, its standard output to out.
func (f *FFmpeg) run(ctx context.Context, out io.Writer, args ...string) error {
	return f.runIn(ctx, f.slots, f.timeout, out, args...)
}

// runIn runs ffmpeg once a place in slots is free, for at most timeout.
func (f *FFmpeg) runIn(ctx context.Context, slots chan struct{}, timeout time.Duration, out io.Writer, args ...string) error {
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-slots }()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.path, args...) //nolint:gosec // a fixed program and arguments this package builds
	stderr := &limited{max: maxStderr}
	cmd.Stdout, cmd.Stderr, cmd.Stdin = out, stderr, nil
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrFFmpeg
	}
	return nil
}

// limited keeps at most max bytes written to it; the rest is dropped.
type limited struct {
	bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); room > 0 {
		l.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func seconds(v float64) string { return strconv.FormatFloat(math.Max(v, 0), 'f', 3, 64) }

// Input is a stretch of one original on disk.
type Input struct {
	Path     string
	From, To float64
}

// Encoding is how a piece is written: MP3 at Bitrate kbit/s, played Tempo times as fast as
// recorded with its pitch kept. A Tempo of 0 or 1 leaves the speed alone.
type Encoding struct {
	Bitrate int
	Tempo   float64
}

// MaxTempo is the fastest a piece is made: a quarter faster than recorded.
const MaxTempo = 1.25

func (e Encoding) valid() bool {
	return e.Bitrate > 0 && (e.Tempo == 0 || (e.Tempo >= 1 && e.Tempo <= MaxTempo))
}

// tempo is the filter that changes the speed, or "" when it stays as recorded.
func (e Encoding) tempo() string {
	if e.Tempo == 0 || e.Tempo == 1 {
		return ""
	}
	return "atempo=" + strconv.FormatFloat(e.Tempo, 'f', 3, 64)
}

// MakeMP3 writes the inputs, joined in order, as one MP3 to out, with no tags or chapters
// carried over.
func (f *FFmpeg) MakeMP3(ctx context.Context, inputs []Input, out string, enc Encoding) error {
	if len(inputs) == 0 || !enc.valid() {
		return ErrInvalid
	}
	return f.run(ctx, io.Discard, mp3Args(inputs, enc, out)...)
}

// Sample writes one stretch of an original to w as MP3, as MakeMP3 would make it, so a
// change can be heard before it is made. The stretch is short, so it waits its turn with the
// pieces.
func (f *FFmpeg) Sample(ctx context.Context, w io.Writer, in Input, enc Encoding) error {
	if !enc.valid() || in.To <= in.From {
		return ErrInvalid
	}
	return f.run(ctx, w, mp3Args([]Input{in}, enc, "pipe:1")...)
}

// mp3Args are ffmpeg's arguments for the inputs joined in order as one MP3 written to out.
func mp3Args(inputs []Input, enc Encoding, out string) []string {
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-y"}
	for _, in := range inputs {
		args = append(args, "-ss", seconds(in.From), "-t", seconds(in.To-in.From), "-i", in.Path)
	}
	tempo := enc.tempo()
	switch {
	case len(inputs) > 1:
		var graph strings.Builder
		for i := range inputs {
			graph.WriteString("[" + strconv.Itoa(i) + ":a:0]")
		}
		graph.WriteString("concat=n=" + strconv.Itoa(len(inputs)) + ":v=0:a=1")
		if tempo != "" {
			graph.WriteString("," + tempo)
		}
		args = append(args, "-filter_complex", graph.String()+"[a]", "-map", "[a]")
	case tempo != "":
		args = append(args, "-map", "0:a:0", "-af", tempo)
	default:
		args = append(args, "-map", "0:a:0")
	}
	return append(args, "-vn", "-map_metadata", "-1", "-map_chapters", "-1", "-c:a", "libmp3lame", "-b:a", strconv.Itoa(enc.Bitrate)+"k", "-id3v2_version", "0", "-f", "mp3", out)
}

// probeTimeout bounds one reading of a file's length.
const probeTimeout = 2 * time.Minute

// Duration is the length in seconds of the first audio in a file on disk. It reads the file
// through without decoding it, so it is true for a file whose header only guesses, and it
// does not wait for a piece being made.
func (f *FFmpeg) Duration(ctx context.Context, path string) (float64, error) {
	var last progressTime
	err := f.runIn(ctx, f.light, probeTimeout, &last, "-hide_banner", "-nostdin", "-loglevel", "error", "-nostats", "-progress", "pipe:1",
		"-i", path, "-map", "0:a:0", "-c", "copy", "-f", "null", "-")
	switch {
	case err != nil:
		return 0, err
	case !last.ok || last.us <= 0:
		return 0, ErrFFmpeg
	}
	return float64(last.us) / 1e6, nil
}

// progressTime keeps the last out_time_us that ffmpeg's -progress report gave.
type progressTime struct {
	rest []byte
	us   int64
	ok   bool
}

func (p *progressTime) Write(b []byte) (int, error) {
	p.rest = append(p.rest, b...)
	for {
		i := bytes.IndexByte(p.rest, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSpace(string(p.rest[:i]))
		p.rest = p.rest[i+1:]
		if v, found := strings.CutPrefix(line, "out_time_us="); found {
			if us, err := strconv.ParseInt(v, 10, 64); err == nil && us >= 0 {
				p.us, p.ok = us, true
			}
		}
	}
	if len(p.rest) > 4096 {
		p.rest = p.rest[:0] // not a report line
	}
	return len(b), nil
}

var silence = regexp.MustCompile(`silence_(start|end)[:=] ?(-?[0-9.]+)`)

// QuietNear is the middle of the pause nearest at, within window seconds of it, in an
// original on disk; at itself when there is none.
func (f *FFmpeg) QuietNear(ctx context.Context, path string, at, window float64) (float64, error) {
	from := math.Max(at-window, 0)
	var report limitedOut
	err := f.run(ctx, &report, "-hide_banner", "-nostdin", "-loglevel", "info", "-ss", seconds(from), "-t", seconds(2*window), "-i", path,
		"-map", "0:a:0", "-af", "silencedetect=noise="+quietLevel+":d="+seconds(quietMin)+",ametadata=mode=print:file=-", "-f", "null", "-")
	if err != nil {
		return at, err
	}
	return nearestPause(report.String(), from, at), nil
}

// limitedOut keeps the first part of ffmpeg's standard output.
type limitedOut struct{ limited }

func (l *limitedOut) Write(p []byte) (int, error) {
	if l.max == 0 {
		l.max = 1 << 20
	}
	return l.limited.Write(p)
}

// nearestPause reads silencedetect's report, whose times count from offset, and answers the
// middle of the pause nearest at.
func nearestPause(report string, offset, at float64) float64 {
	best, start := at, math.NaN()
	bestGap := math.Inf(1)
	for _, m := range silence.FindAllStringSubmatch(report, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		v += offset
		if m[1] == "start" {
			start = v
			continue
		}
		if !math.IsNaN(start) {
			mid := (start + v) / 2
			if gap := math.Abs(mid - at); gap < bestGap {
				best, bestGap = mid, gap
			}
			start = math.NaN()
		}
	}
	return best
}
