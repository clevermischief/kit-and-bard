// Package audiocut plans how a connected title's original files become pieces Yoto takes
// and makes each piece with FFmpeg run as a separate program: cut, joined and
// converted to MP3. An MP3 file that already fits one track goes as it is, with no FFmpeg
// at all. Nothing here does network I/O.
package audiocut

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strconv"
	"strings"
)

// Layouts the parent chooses from.
const (
	LayoutWhole  = "whole"  // the fewest pieces the limits allow, cut between chapters where it can
	LayoutParts  = "parts"  // one piece per chapter, a long chapter in several
	LayoutChunks = "chunks" // chapters grouped near a length, a long one cut at a quiet moment
)

// MP3 is the type every piece goes to Yoto as.
const MP3 = "audio/mpeg"

// Bitrate is what a converted piece is encoded at, in kbit/s: an hour stays under 100 MB.
const Bitrate = 192

var (
	ErrInvalid = errors.New("invalid copy plan request")
	// ErrNeedsFFmpeg is a title whose pieces must be cut or converted on a server without
	// FFmpeg.
	ErrNeedsFFmpeg = errors.New("copying this title needs FFmpeg")
)

// File is one original of the title, as the service lists it.
type File struct {
	ID          string
	ContentType string
	Size        int64
	Seconds     float64
	Start       float64 // on the title's timeline
	ETag        string
}

// Chapter is one of the title's parts on its timeline.
type Chapter struct {
	Number  int
	Title   string
	Start   float64
	Seconds float64
}

// Limits are one track's: Yoto's 60 minutes and 100 MB.
type Limits struct {
	TrackSeconds float64
	TrackBytes   int64
}

// Segment is part of one original, in seconds from its start.
type Segment struct {
	File     string
	From, To float64
}

// Piece is one planned track: where it is on the title's timeline, the chapters it holds,
// and the segments of the originals it is made of. Whole means it is one MP3 original as it
// is. QuietFrom and QuietTo say a boundary falls inside a chapter, so the cut may move to a
// quiet moment nearby.
type Piece struct {
	ID                 string
	Number             int
	Title              string
	Parts              []int
	OfPart             [2]int
	Start, Seconds     float64
	Bytes              int64 // an estimate unless Whole
	Segments           []Segment
	Whole              bool
	QuietFrom, QuietTo bool
	ETag               string
}

// span is a stretch of the title's timeline the planner works with.
type span struct {
	from, to float64
	title    string
	parts    []int
	of       [2]int
	cutFrom  bool // starts inside a chapter
	cutTo    bool // ends inside a chapter
}

// Request is what a plan is made from: the originals and chapters, the layout and, for
// chunks, the target length in seconds, a track's limits, and whether FFmpeg is here to
// cut, join and convert.
type Request struct {
	Files    []File
	Chapters []Chapter
	Layout   string
	Target   float64
	Limits   Limits
	FFmpeg   bool
	// Tempo is how many times as fast as recorded the pieces will play: 0 or 1 as recorded.
	// A track's limits and Target then count the time a piece plays for, and every piece is
	// made by FFmpeg.
	Tempo float64
}

// Plan lays a title's originals out as pieces for a layout.
func Plan(r Request) ([]Piece, error) {
	files, chapters, layout, target, lim, ffmpeg := r.Files, r.Chapters, r.Layout, r.Target, r.Limits, r.FFmpeg
	if len(files) == 0 || lim.TrackSeconds <= 0 || lim.TrackBytes <= 0 || (layout == LayoutChunks) != (target > 0) {
		return nil, ErrInvalid
	}
	tempo, err := speedOf(r)
	if err != nil {
		return nil, err
	}
	if !ffmpeg {
		return wholeFiles(files, chapters, lim)
	}
	// A piece played faster takes that much more of its original.
	lim.TrackSeconds, lim.TrackBytes, target = lim.TrackSeconds*tempo, int64(float64(lim.TrackBytes)*tempo), target*tempo
	spans, err := layoutSpans(partsOf(files, chapters), layout, lim, target)
	if err != nil {
		return nil, err
	}
	out := pieces(spans, files, layout, r.Target, lim)
	if tempo != 1 {
		faster(out, files, layout, r.Target, tempo)
	}
	return out, nil
}

// speedOf is the speed a request asks for: as recorded when it asks for none, and never one
// outside what is offered or one that FFmpeg is not here to make.
func speedOf(r Request) (float64, error) {
	switch {
	case r.Tempo == 0 || r.Tempo == 1:
		return 1, nil
	case r.Tempo < 1 || r.Tempo > MaxTempo:
		return 0, ErrInvalid
	case !r.FFmpeg:
		return 0, ErrNeedsFFmpeg
	}
	return r.Tempo, nil
}

// layoutSpans cuts a title's parts as a layout asks.
func layoutSpans(parts []span, layout string, lim Limits, target float64) ([]span, error) {
	switch layout {
	case LayoutWhole:
		return wholeSpans(parts, lim), nil
	case LayoutParts:
		var spans []span
		for _, p := range parts {
			spans = append(spans, cutSpan(p, lim, lim.TrackSeconds)...)
		}
		return spans, nil
	case LayoutChunks:
		return chunkSpans(parts, lim, target), nil
	}
	return nil, ErrInvalid
}

// faster marks pieces as played tempo times as fast: none is an original passed on as it
// is, each is that much smaller, and its id and tag say so, so it is never taken for the
// piece as recorded.
func faster(out []Piece, files []File, layout string, target, tempo float64) {
	for i := range out {
		p := &out[i]
		p.Whole, p.Bytes = false, int64(p.Seconds*bytesPerSecond()/tempo)
		p.ID, p.ETag = identity(*p, files, layout+"@"+strconv.FormatFloat(tempo, 'f', 2, 64), target)
	}
}

// wholeFiles is the plan without FFmpeg: each original as one piece, possible only when every
// one is MP3 and fits a track.
func wholeFiles(files []File, chapters []Chapter, lim Limits) ([]Piece, error) {
	out := make([]Piece, 0, len(files))
	for i, f := range files {
		if f.ContentType != MP3 || f.Seconds > lim.TrackSeconds+1 || f.Size > lim.TrackBytes {
			return nil, ErrNeedsFFmpeg
		}
		p := span{from: f.Start, to: f.Start + f.Seconds}
		p.title, p.parts = labelOf(p, chapters)
		piece := Piece{Number: i + 1, Title: p.title, Parts: p.parts, Start: f.Start, Seconds: f.Seconds, Bytes: f.Size, Whole: true,
			Segments: []Segment{{File: f.ID, From: 0, To: f.Seconds}}}
		piece.ID, piece.ETag = identity(piece, files, "files", 0)
		out = append(out, piece)
	}
	return out, nil
}

// partsOf are the title's chapters, or each original as a part when it lists none.
func partsOf(files []File, chapters []Chapter) []span {
	end := files[len(files)-1].Start + files[len(files)-1].Seconds
	var out []span
	for _, ch := range chapters {
		from, to := math.Max(ch.Start, 0), math.Min(ch.Start+ch.Seconds, end)
		if to-from > 0.05 {
			out = append(out, span{from: from, to: to, title: ch.Title, parts: []int{ch.Number}})
		}
	}
	if len(out) > 0 {
		return out
	}
	for i, f := range files {
		out = append(out, span{from: f.Start, to: f.Start + f.Seconds, parts: []int{i + 1}})
	}
	return out
}

// bytesPerSecond is the rate a converted piece is counted at, with room for an original
// passed on as it is at a higher rate.
func bytesPerSecond() float64 { return Bitrate * 1000 / 8 }

// fits reports whether a stretch fits one track.
func fits(from, to float64, lim Limits) bool {
	return to-from <= lim.TrackSeconds+0.5 && (to-from)*bytesPerSecond() <= float64(lim.TrackBytes)*0.95
}

// cutSpan is a chapter as one piece, or cut evenly into the fewest pieces of at most length
// seconds that each fit a track.
func cutSpan(p span, lim Limits, length float64) []span {
	seconds := p.to - p.from
	n := int(math.Ceil(seconds/math.Min(length, lim.TrackSeconds) - 1e-6))
	for n < 10000 && !fits(p.from, p.from+seconds/float64(max(n, 1)), lim) {
		n++
	}
	if n <= 1 {
		return []span{p}
	}
	out := make([]span, 0, n)
	for i := range n {
		s := p
		s.from, s.to = p.from+seconds*float64(i)/float64(n), p.from+seconds*float64(i+1)/float64(n)
		s.of, s.cutFrom, s.cutTo = [2]int{i + 1, n}, i > 0 || p.cutFrom, i < n-1 || p.cutTo
		out = append(out, s)
	}
	return out
}

// wholeSpans groups whole chapters into the longest pieces a track takes, cutting a chapter
// only when it is too long for one.
func wholeSpans(parts []span, lim Limits) []span {
	var out []span
	for _, p := range parts {
		last := len(out) - 1
		if last >= 0 && out[last].of == [2]int{} && fits(out[last].from, p.to, lim) {
			out[last].to, out[last].parts = p.to, append(out[last].parts, p.parts...)
			continue
		}
		out = append(out, cutSpan(p, lim, lim.TrackSeconds)...)
	}
	return out
}

// shortPart is a chapter joined to the next whatever the length: opening credits.
const shortPart = 120.0

// chunkSpans groups whole chapters up to about target seconds, joins a very short one to its
// neighbour, and cuts a long one into pieces near target.
func chunkSpans(parts []span, lim Limits, target float64) []span {
	var out []span
	for i, p := range parts {
		last := len(out) - 1
		joinable := last >= 0 && out[last].of == [2]int{} && fits(out[last].from, p.to, lim)
		short := last >= 0 && (out[last].to-out[last].from < shortPart || p.to-p.from < shortPart && i == len(parts)-1)
		if joinable && (p.to-out[last].from <= target*1.15 || short) {
			out[last].to, out[last].parts = p.to, append(out[last].parts, p.parts...)
			continue
		}
		if p.to-p.from > target*1.5 {
			out = append(out, cutSpan(p, lim, target)...)
			continue
		}
		out = append(out, p)
	}
	return out
}

// pieces turns spans into pieces with the originals' segments that make each.
func pieces(spans []span, files []File, layout string, target float64, lim Limits) []Piece {
	out := make([]Piece, 0, len(spans))
	for i, s := range spans {
		p := Piece{Number: i + 1, Title: s.title, Parts: s.parts, OfPart: s.of, Start: ms(s.from), Seconds: ms(s.to - s.from),
			Bytes: int64((s.to - s.from) * bytesPerSecond()), QuietFrom: s.cutFrom, QuietTo: s.cutTo}
		for _, f := range files {
			from, to := math.Max(s.from, f.Start), math.Min(s.to, f.Start+f.Seconds)
			if to-from > 0.01 {
				p.Segments = append(p.Segments, Segment{File: f.ID, From: ms(from - f.Start), To: ms(to - f.Start)})
			}
		}
		if f, ok := wholeMP3(p, files, lim); ok {
			p.Whole, p.Bytes = true, f.Size
		}
		p.ID, p.ETag = identity(p, files, layout, target)
		out = append(out, p)
	}
	return out
}

// wholeMP3 is the original a piece is all of, when that is an MP3 that fits a track as it is.
func wholeMP3(p Piece, files []File, lim Limits) (File, bool) {
	if len(p.Segments) != 1 || p.QuietFrom || p.QuietTo {
		return File{}, false
	}
	s, f := p.Segments[0], fileByID(files, p.Segments[0].File)
	whole := s.From < 0.05 && s.To > f.Seconds-0.05
	return f, whole && f.ContentType == MP3 && f.Seconds <= lim.TrackSeconds+1 && f.Size <= lim.TrackBytes
}

// ms keeps a time to the millisecond, so sums of lengths compare as they should.
func ms(v float64) float64 { return math.Round(v*1000) / 1000 }

func fileByID(files []File, id string) File {
	for _, f := range files {
		if f.ID == id {
			return f
		}
	}
	return File{}
}

// labelOf names a whole original by the chapters inside it.
func labelOf(p span, chapters []Chapter) (string, []int) {
	var title string
	var parts []int
	for _, ch := range chapters {
		if ch.Start >= p.from-0.5 && ch.Start < p.to-0.5 {
			if title == "" {
				title = ch.Title
			}
			parts = append(parts, ch.Number)
		}
	}
	if parts == nil {
		parts = []int{}
	}
	return title, parts
}

// identity is a piece's id and tag: the same originals, layout and stretch give the same id,
// and a changed original gives a new tag, so a piece copied before is found again.
func identity(p Piece, files []File, layout string, target float64) (string, string) {
	var key strings.Builder
	key.WriteString(layout + "|" + strconv.FormatFloat(target, 'f', 0, 64))
	for _, s := range p.Segments {
		key.WriteString("|" + s.File + ":" + strconv.FormatFloat(s.From, 'f', 3, 64) + "-" + strconv.FormatFloat(s.To, 'f', 3, 64))
	}
	id := sha256.Sum256([]byte(key.String()))
	for _, s := range p.Segments {
		key.WriteString("|" + fileByID(files, s.File).ETag)
	}
	tag := sha256.Sum256([]byte(key.String()))
	return "pc-" + hex.EncodeToString(id[:10]), `"` + hex.EncodeToString(tag[:12]) + `"`
}
