package services

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// The files feature of media-catalog, major 1: a title's original files as they
// are, with the title's chapters across them. The service only passes the originals on;
// Kit & Bard plans and cuts the pieces itself (internal/audiocut). A read: it starts no
// playback and moves no position. Only a key the service granted "files" sees it.

// FeatureFiles is the catalog feature and the grant that let a key copy titles.
const FeatureFiles = "files"

// MaxFileBytes bounds one original this client reads: a long book in one file is about a
// gigabyte. The copy spool holds the caller to its own, smaller limit.
const MaxFileBytes = 4 << 30

const (
	maxFiles    = 2000
	maxChapters = 5000
	maxETag     = 200
	fileTimeout = 30 * time.Minute // one original of a few gigabytes on the home network
)

// FailFiles is a title the service will not let be copied now (409 on files).
const FailFiles = "files_unavailable"

// FailPreparing is a title whose files the service is still getting (409 on files with a
// Retry-After), as when it downloads a bought book first. Asking again after Failure.Wait
// carries on the same preparation.
const FailPreparing = "files_preparing"

// File is one original file of a title: its type, exact size and length, and where it
// starts on the title's timeline, in seconds.
type File struct {
	ID          string
	Number      int
	ContentType string
	Size        int64
	Seconds     float64
	Start       float64
	ETag        string
}

// Chapter is one of the title's parts on its timeline; it may cross files.
type Chapter struct {
	Number  int
	Title   string
	Start   float64
	Seconds float64
}

// Files is a title's originals in playing order and its chapters (perhaps none).
type Files struct {
	Files    []File
	Chapters []Chapter
}

// FileBody is one original as it arrives, with its stated length. The caller reads it whole,
// refuses a body shorter than Length, and closes it.
type FileBody struct {
	io.ReadCloser
	ContentType string
	Length      int64
	ETag        string
}

func (FileBody) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

type wireFiles struct {
	Files    []wireFile    `json:"files"`
	Chapters []wireChapter `json:"chapters"`
}

type wireFile struct {
	ID              string  `json:"id"`
	Number          int     `json:"number"`
	ContentType     string  `json:"content_type"`
	SizeBytes       int64   `json:"size_bytes"`
	DurationSeconds float64 `json:"duration_seconds"`
	StartSeconds    float64 `json:"start_seconds"`
	ETag            string  `json:"etag"`
}

type wireChapter struct {
	Number          int     `json:"number"`
	Title           string  `json:"title"`
	StartSeconds    float64 `json:"start_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
}

func listenerQuery(listener string) url.Values {
	query := url.Values{}
	if listener != "" {
		query.Set("listener", listener)
	}
	return query
}

// files reads a title's originals, for a listener or for none.
func (c catalog) files(ctx context.Context, t target, id, listener string) (Files, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"items", id, "files"}, query: listenerQuery(listener)})
	if err != nil {
		return Files{}, filesFailure(err)
	}
	var w wireFiles
	if err := decode(data, &w); err != nil {
		return Files{}, err
	}
	return filesFrom(w)
}

// filesFrom checks the list: files numbered from 1 in order, unique ids, an audio type, a
// size and length, each starting where the one before ends. Chapters outside the title or
// shaped wrong are left out.
func filesFrom(w wireFiles) (Files, error) {
	if len(w.Files) == 0 || len(w.Files) > maxFiles || len(w.Chapters) > maxChapters {
		return Files{}, Failure{Code: FailAnswer}
	}
	out := Files{Files: make([]File, 0, len(w.Files)), Chapters: []Chapter{}}
	seen, end := map[string]bool{}, 0.0
	for i, f := range w.Files {
		file, ok := fileFrom(f, i+1, end)
		if !ok || seen[f.ID] {
			return Files{}, Failure{Code: FailAnswer}
		}
		seen[f.ID], end = true, file.Start+file.Seconds
		out.Files = append(out.Files, file)
	}
	for _, ch := range w.Chapters {
		if ch.Number >= 1 && ch.Number <= 100000 && ch.StartSeconds >= 0 && ch.DurationSeconds > 0 && ch.StartSeconds < end {
			out.Chapters = append(out.Chapters, Chapter{Number: ch.Number, Title: clip(ch.Title, maxTitle), Start: ch.StartSeconds, Seconds: ch.DurationSeconds})
		}
	}
	slices.SortStableFunc(out.Chapters, func(a, b Chapter) int { return cmp.Compare(a.Start, b.Start) })
	return out, nil
}

// fileFrom checks one file, number n, which should start about where the last ended.
func fileFrom(f wireFile, n int, end float64) (File, bool) {
	media, _, err := mime.ParseMediaType(f.ContentType)
	ok := err == nil && strings.HasPrefix(media, "audio/") && f.Number == n && validID(f.ID) && validETag(f.ETag) &&
		f.SizeBytes > 0 && f.SizeBytes <= MaxFileBytes && f.DurationSeconds > 0 && f.DurationSeconds < 1e7 && math.Abs(f.StartSeconds-end) <= 1
	return File{ID: f.ID, Number: f.Number, ContentType: media, Size: f.SizeBytes, Seconds: f.DurationSeconds, Start: f.StartSeconds, ETag: f.ETag}, ok
}

// validETag accepts a tag as HTTP writes one: visible ASCII, bounded.
func validETag(tag string) bool {
	if tag == "" || len(tag) > maxETag {
		return false
	}
	for i := 0; i < len(tag); i++ {
		if tag[i] <= ' ' || tag[i] > '~' {
			return false
		}
	}
	return true
}

// openFile starts reading one original. It must be audio and say its length, within
// MaxFileBytes.
func (c catalog) openFile(ctx context.Context, t target, id, file, listener string) (FileBody, error) {
	resp, err := c.send(ctx, t, call{method: http.MethodGet, segments: []string{"items", id, "files", file}, query: listenerQuery(listener), accept: "audio/*"})
	if err != nil {
		return FileBody{}, filesFailure(err)
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch {
	case resp.StatusCode != http.StatusOK || err != nil || !strings.HasPrefix(media, "audio/") || resp.ContentLength <= 0:
		_ = resp.Body.Close()
		return FileBody{}, Failure{Code: FailAnswer}
	case resp.ContentLength > MaxFileBytes:
		_ = resp.Body.Close()
		return FileBody{}, Failure{Code: FailTooLarge}
	}
	return FileBody{ReadCloser: resp.Body, ContentType: media, Length: resp.ContentLength, ETag: resp.Header.Get("ETag")}, nil
}

// filesFailure names a 409 on files for what it is there: a title whose files are still
// being prepared when the service said to ask again, else one that cannot be copied.
func filesFailure(err error) error {
	var failure Failure
	if !errors.As(err, &failure) || failure.Code != FailListener {
		return err
	}
	if failure.Wait > 0 {
		return Failure{Code: FailPreparing, Wait: failure.Wait, Progress: failure.Progress}
	}
	return Failure{Code: FailFiles}
}

// TitleFiles lists a title's originals and chapters. It answers only when the connection
// says the service offers files and granted them to the key.
func (s *Service) TitleFiles(ctx context.Context, id int64, item, listener string) (Files, error) {
	if listener != "" && !validID(listener) {
		return Files{}, ErrInvalid
	}
	t, err := s.grantedTarget(ctx, id, item, FeatureFiles, FeatureFiles)
	if err != nil {
		return Files{}, err
	}
	files, err := s.catalog.files(ctx, t, item, listener)
	return files, s.note(id, "files", err)
}

// OpenFile starts reading one original through the files client: the same guarded
// connections, with time for a large file.
func (s *Service) OpenFile(ctx context.Context, id int64, item, file, listener string) (FileBody, error) {
	if !validID(file) || (listener != "" && !validID(listener)) {
		return FileBody{}, ErrInvalid
	}
	t, err := s.grantedTarget(ctx, id, item, FeatureFiles, FeatureFiles)
	if err != nil {
		return FileBody{}, err
	}
	body, err := s.files.openFile(ctx, t, item, file, listener)
	return body, s.note(id, "file", err)
}

// grantedTarget is itemTarget for a call the connection must offer: the catalog feature
// (or "" for none) and the grant the service said the key has. The service is not asked
// when either is missing.
func (s *Service) grantedTarget(ctx context.Context, id int64, item, feature, grant string) (target, error) {
	if !validID(item) {
		return target{}, ErrInvalid
	}
	row, err := s.store.ConnectedService(ctx, id)
	if err != nil {
		return target{}, err
	}
	if (feature != "" && !slices.Contains(row.Features, feature)) || !slices.Contains(row.Grants, grant) {
		return target{}, Failure{Code: FailGrant}
	}
	return s.sealer.open(row.Sealed)
}

// roundSeconds keeps a length the way a report carries it: to the millisecond.
func roundSeconds(seconds float64) float64 { return math.Round(seconds*1000) / 1000 }
