package studio

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
	"kitandbard/internal/services"
)

// Making a kept file fit a card. A parent's own file that is too long or too big for
// one Yoto track is kept in Studio files and made into pieces on this server by the
// copy jobs: cut at pauses, converted to MP3 and, when the parent asks, played a little
// faster. The kept file is read where it lies and is never changed, moved or removed here;
// only the pieces pass through the copy spool. Nothing is recorded in copied_audio: the
// draft's own place holder says which file a piece came from, where, and at what speed.

// KeptSource reads the audio a parent kept in Studio files.
type KeptSource interface {
	// KeptAudio is one kept audio file on this server's disk; ErrKeptGone when there is none.
	KeptAudio(ctx context.Context, id int64) (KeptAudio, error)
	// Keeping reports whether a new file would be kept now: the parent may turn keeping
	// off in Settings.
	Keeping(ctx context.Context) bool
}

// KeptAudio is one kept audio file: where it lies and what Studio files knows of it.
type KeptAudio struct {
	Path        string
	Name        string
	ContentType string
	Bytes       int64
	SHA256      string
}

// KeptPlan is a kept file laid out as pieces: the file as recorded, and each piece with
// how long it plays at the speed asked for.
type KeptPlan struct {
	Name    string
	Seconds float64 // the file's length as recorded
	Bytes   int64
	Layout  string
	Tempo   int
	// Chapters is how many chapters the file's own marks give: 0 for a file with none, and
	// then the parts layout is the same as the whole one.
	Chapters int
	Pieces   []audiocut.Piece // Start and Seconds are on the file's own timeline
}

var (
	// ErrNoFit means this server cannot make pieces from kept files: it has no Studio files,
	// no FFmpeg, no spool folder or no way to send a piece to Yoto.
	ErrNoFit = errors.New("making kept audio fit is unavailable")
	// ErrKeptGone means the kept file is not there, or is not audio.
	ErrKeptGone = errors.New("kept audio not found")
	// ErrNotAudio means FFmpeg found no audio it can read in the file.
	ErrNotAudio = errors.New("kept file holds no audio FFmpeg reads")
)

const (
	// FailKeptGone is a piece whose kept file has gone from Studio files.
	FailKeptGone = "copy_kept_gone"
	// FailNotAudio is a kept file FFmpeg reads no audio from.
	FailNotAudio = "copy_not_audio"

	// keptFile starts the name of a kept file's one original. The rest is the start of the
	// file's own hash, so a piece's id is of that file: should another file ever stand under
	// the same number in Studio files, its pieces are other pieces and none is made.
	keptFile       = "kept"
	minKeptChapter = 1.0     // seconds: a mark closer than this to the one before is the same mark
	maxKeptLengths = 64      // lengths remembered, by the file's hash
	sampleSeconds  = 20.0    // how much a sample plays for
	maxSampleBytes = 2 << 20 // a sample at 192 kbit/s is well under this
	tempoStep      = 5       // speeds are whole steps of five in a hundred
	maxTempo       = 125     // audiocut.MaxTempo, in hundredths
	maxKeptName    = 4 * 255 // bytes of a kept file's name in a draft
	maxKeptSeconds = 1000 * 3600.0
)

// validTempo accepts the speeds offered: as recorded (0 or 100), or faster in steps of five
// in a hundred up to a quarter.
func validTempo(tempo int) bool {
	return tempo == 0 || (tempo >= 100 && tempo <= maxTempo && tempo%tempoStep == 0)
}

// tempoOf is a speed in hundredths as a factor: 110 is 1.1, and 0 is as recorded.
func tempoOf(tempo int) float64 {
	if tempo <= 0 {
		return 1
	}
	return float64(tempo) / 100
}

// Fitting reports whether this server can make pieces from kept files.
func (s *Service) Fitting() bool {
	return s.opts.Kept != nil && s.opts.FFmpeg != nil && s.opts.Putter != nil && s.opts.SpoolDir != ""
}

// FitOffered reports whether a parent's new file can be kept and cut now. With keeping
// turned off a file already kept is still cut, but a new one has nowhere to be kept, so
// the page sends it the usual way and does not offer.
func (s *Service) FitOffered(ctx context.Context) bool {
	return s.Fitting() && s.opts.Kept.Keeping(ctx)
}

// keptOriginal reads a kept file and its length, as the one original of a title.
func (s *Service) keptOriginal(ctx context.Context, id int64) (KeptAudio, services.Files, error) {
	kept, err := s.opts.Kept.KeptAudio(ctx, id)
	if err != nil {
		return KeptAudio{}, services.Files{}, err
	}
	fact, err := s.keptFacts(ctx, kept)
	if err != nil {
		return KeptAudio{}, services.Files{}, err
	}
	seconds := fact.seconds
	file := services.File{ID: keptFile + "-" + kept.SHA256[:min(16, len(kept.SHA256))], Number: 1, ContentType: kept.ContentType, Size: kept.Bytes, Seconds: seconds, ETag: `"` + kept.SHA256 + `"`}
	return kept, services.Files{Files: []services.File{file}, Chapters: fact.chapters}, nil
}

// keptFact is what Studio reads from a kept file once: its length in seconds and the
// chapters its own marks give.
type keptFact struct {
	seconds  float64
	chapters []services.Chapter
}

// keptFacts reads a kept file's length and chapter marks, once for each file's content.
// Marks that cannot be read are no marks: the file is then cut by length alone.
func (s *Service) keptFacts(ctx context.Context, kept KeptAudio) (keptFact, error) {
	s.mu.Lock()
	fact, known := s.keptRead[kept.SHA256]
	s.mu.Unlock()
	if known {
		return fact, nil
	}
	seconds, err := s.opts.FFmpeg.Duration(ctx, kept.Path)
	switch {
	case ctx.Err() != nil:
		return keptFact{}, ctx.Err()
	case err != nil || seconds <= 0 || seconds > maxKeptSeconds:
		return keptFact{}, ErrNotAudio
	}
	marks, err := s.opts.FFmpeg.Chapters(ctx, kept.Path)
	if ctx.Err() != nil {
		return keptFact{}, ctx.Err()
	}
	if err != nil {
		s.opts.Logger.InfoContext(ctx, "studio: a kept file's chapter marks could not be read", "err", err)
	}
	fact = keptFact{seconds: seconds, chapters: bookChapters(marks, seconds)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.keptRead) >= maxKeptLengths {
		clear(s.keptRead)
	}
	s.keptRead[kept.SHA256] = fact
	return fact, nil
}

// bookChapters makes a file's chapter marks into chapters that cover the whole file: each
// runs to the next mark and the last to the file's end, and the first starts where the file
// does, so nothing before, between or after the marks is lost. Fewer than two marks inside
// the file are no chapters, and neither are more than a draft holds.
func bookChapters(marks []audiocut.Chapter, seconds float64) []services.Chapter {
	var starts []audiocut.Chapter
	for _, m := range marks {
		if m.Start < seconds-minKeptChapter && (len(starts) == 0 || m.Start >= starts[len(starts)-1].Start+minKeptChapter) {
			starts = append(starts, m)
		}
	}
	if len(starts) < 2 || len(starts) > maxCopyPieces {
		return nil
	}
	out := make([]services.Chapter, len(starts))
	for i, m := range starts {
		from, to := m.Start, seconds
		if i == 0 {
			from = 0
		}
		if i+1 < len(starts) {
			to = starts[i+1].Start
		}
		out[i] = services.Chapter{Number: i + 1, Title: trackTitle(m.Title), Start: from, Seconds: to - from}
	}
	return out
}

// PlanKept lays a kept file out as pieces for a layout and a speed, within Yoto's limits. A
// read: nothing is made or uploaded.
func (s *Service) PlanKept(ctx context.Context, media int64, layout string, target, tempo int) (KeptPlan, error) {
	if !s.Fitting() {
		return KeptPlan{}, ErrNoFit
	}
	if media < 1 || !validTempo(tempo) || target < 0 {
		return KeptPlan{}, ErrInvalid
	}
	kept, files, err := s.keptOriginal(ctx, media)
	if err != nil {
		return KeptPlan{}, err
	}
	pieces, err := s.cutPlan(files, layout, target, tempo)
	if err != nil {
		return KeptPlan{}, err
	}
	return KeptPlan{Name: kept.Name, Seconds: files.Files[0].Seconds, Bytes: kept.Bytes, Layout: layout, Tempo: max(tempo, 100),
		Chapters: len(files.Chapters), Pieces: pieces}, nil
}

// SampleKept is a short stretch of a kept file from at seconds, as MP3 at the speed asked
// for, so the parent hears a change before it is made.
func (s *Service) SampleKept(ctx context.Context, media int64, at float64, tempo int) ([]byte, error) {
	if !s.Fitting() {
		return nil, ErrNoFit
	}
	if media < 1 || !validTempo(tempo) || at < 0 || at > maxKeptSeconds {
		return nil, ErrInvalid
	}
	kept, files, err := s.keptOriginal(ctx, media)
	if err != nil {
		return nil, err
	}
	// The stretch is as long as it takes to play for sampleSeconds, and ends with the file.
	length := files.Files[0].Seconds
	from := min(at, max(0, length-1))
	to := min(length, from+sampleSeconds*tempoOf(tempo))
	out := &capped{max: maxSampleBytes}
	err = s.opts.FFmpeg.Sample(ctx, out, audiocut.Input{Path: kept.Path, From: from, To: to}, audiocut.Encoding{Bitrate: audiocut.Bitrate, Tempo: tempoOf(tempo)})
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil || out.Len() == 0:
		return nil, ErrNotAudio
	}
	return out.Bytes(), nil
}

// capped keeps at most max bytes written to it.
type capped struct {
	bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// keptTitle names a piece of a kept file for the reuse list: the file's name without its
// ending, and the piece's number when there are several.
func keptTitle(name string, piece audiocut.Piece, of int) string {
	stem := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	if of > 1 {
		stem += " (" + strconv.Itoa(piece.Number) + ")"
	}
	return trackTitle(stem)
}

// keptFailure is a piece's failure code for an error reading its kept file.
func keptFailure(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrKeptGone):
		return FailKeptGone, true
	case errors.Is(err, ErrNotAudio):
		return FailNotAudio, true
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return FailCancelled, true
	}
	return "", false
}

// boundedKept reports whether a place holder that names a kept file is within bounds: no
// service, a speed that is offered, and a stretch of the file.
func boundedKept(c *builder.Copy) bool {
	return c.Service == 0 && c.Item == "" && validTempo(c.Tempo) && len(c.Name) <= maxKeptName &&
		c.From >= 0 && c.To >= c.From && c.To <= maxKeptSeconds
}
