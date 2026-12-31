package audiocut

import (
	"bufio"
	"bytes"
	"context"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A book file's own chapter marks. FFmpeg prints a file's tags and chapters as text
// (its "ffmetadata" form); only the chapters are read here.

const (
	marksTimeout = time.Minute
	maxMarksText = 1 << 20 // a book's marks are a few kilobytes
	maxMarks     = 2000
	maxMarkTitle = 400 // bytes kept of one chapter's title
)

// Chapters reads the chapter marks a file carries, in order, each with where it starts and
// how long it runs, in seconds. A file with none answers none: that is not an error.
func (f *FFmpeg) Chapters(ctx context.Context, path string) ([]Chapter, error) {
	out := &limited{max: maxMarksText}
	err := f.runIn(ctx, f.light, marksTimeout, out, "-hide_banner", "-nostdin", "-loglevel", "error", "-i", path, "-f", "ffmetadata", "pipe:1")
	if err != nil {
		return nil, err
	}
	return parseChapters(out.Bytes()), nil
}

// parseChapters reads the [CHAPTER] sections of FFmpeg's metadata text. Each has a time
// base, a start and an end in that base, and perhaps a title. A section that does not say
// where it starts and ends is left out. The chapters come back in order of their start.
func parseChapters(text []byte) []Chapter {
	var r marksReader
	lines := bufio.NewScanner(bytes.NewReader(text))
	lines.Buffer(make([]byte, 0, 64<<10), maxMarksText)
	for lines.Scan() {
		line := lines.Text()
		for carriesOn(line) && lines.Scan() { // a title of several lines is one value
			line = line[:len(line)-1] + " " + lines.Text()
		}
		r.read(line)
	}
	r.flush()
	out := r.out
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	for i := range out {
		out[i].Number = i + 1
	}
	return out
}

// marksReader gathers chapters from the text a line at a time.
type marksReader struct {
	out []Chapter
	cur *mark // the [CHAPTER] section being read, or nil outside one
}

// flush ends the section being read and keeps it if it says where it starts and ends.
func (r *marksReader) flush() {
	if r.cur != nil && r.cur.ok() && len(r.out) < maxMarks {
		r.out = append(r.out, r.cur.chapter())
	}
	r.cur = nil
}

func (r *marksReader) read(line string) {
	switch {
	case strings.HasPrefix(line, "["): // [CHAPTER], [STREAM] or any other section
		r.flush()
		if line == "[CHAPTER]" {
			r.cur = &mark{base: 1e-9} // FFmpeg's default time base is nanoseconds
		}
	case r.cur == nil || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#"):
	default:
		if key, value, found := strings.Cut(line, "="); found {
			r.cur.set(key, value)
		}
	}
}

// carriesOn reports whether a line ends in a backslash of its own, which FFmpeg writes
// before a line break inside a value.
func carriesOn(line string) bool {
	n := 0
	for n < len(line) && line[len(line)-1-n] == '\\' {
		n++
	}
	return n%2 == 1
}

// mark is one [CHAPTER] section as it is read.
type mark struct {
	base       float64 // seconds in one unit of start and end
	start, end float64
	hasStart   bool
	hasEnd     bool
	title      string
}

func (m *mark) set(key, value string) {
	switch key {
	case "TIMEBASE":
		num, den, found := strings.Cut(value, "/")
		n, err1 := strconv.ParseFloat(num, 64)
		d, err2 := strconv.ParseFloat(den, 64)
		if found && err1 == nil && err2 == nil && n > 0 && d > 0 {
			m.base = n / d
		}
	case "START":
		if v, err := strconv.ParseFloat(value, 64); err == nil && v >= 0 {
			m.start, m.hasStart = v, true
		}
	case "END":
		if v, err := strconv.ParseFloat(value, 64); err == nil && v >= 0 {
			m.end, m.hasEnd = v, true
		}
	case "title":
		m.title = unescapeMark(value)
	}
}

func (m *mark) ok() bool { return m.hasStart && m.hasEnd && m.end > m.start }

func (m *mark) chapter() Chapter {
	return Chapter{Title: m.title, Start: m.start * m.base, Seconds: (m.end - m.start) * m.base}
}

// unescapeMark takes FFmpeg's backslashes off a title ("\=", "\;", "\#", "\\") and keeps a
// bounded, single-line, valid text.
func unescapeMark(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) {
			i++
		}
		b.WriteByte(value[i])
	}
	title := strings.ToValidUTF8(b.String(), "")
	title = strings.Join(strings.Fields(title), " ")
	for len(title) > maxMarkTitle {
		title = title[:len(title)-1]
	}
	return strings.ToValidUTF8(title, "")
}
