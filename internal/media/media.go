// Package media keeps Studio's working files: audio added to drafts, pictures pulled
// into Pixel Lab and the pictures behind own covers, so a parent can use them again later.
// Files sit in one folder, named by their SHA-256, so the same file is kept once; the
// Studio store lists them. A deployment can turn the whole store off (a hosted Studio keeps
// nothing); otherwise the parent turns it on or off and sets a size limit in Settings.
package media

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Kinds of file kept.
const (
	KindAudio   = "audio"
	KindPicture = "picture"
	KindCover   = "cover"
)

// Largest file of each kind: an audio file as Yoto takes it (100 MB) with room for a
// lossless original, and a picture as the cover and Pixel Lab take it.
// MaxAudioBytes is the biggest audio file kept.
const MaxAudioBytes = maxAudioBytes

const (
	maxAudioBytes   = 500 << 20
	maxPictureBytes = 25 << 20
	maxName         = 240
	listLimit       = 2000
)

var (
	ErrDisabled = errors.New("studio files are off")
	ErrFull     = errors.New("studio files are over their limit")
	ErrInvalid  = errors.New("not a file studio keeps")
	ErrNotFound = errors.New("no such studio file")
)

// Item is one kept file.
type Item struct {
	ID          int64
	Kind        string
	Name        string
	ContentType string
	Bytes       int64
	SHA256      string
	CreatedAt   time.Time
	UsedAt      time.Time
}

// Settings are the parent's choices. LimitBytes 0 is no limit.
type Settings struct {
	Enabled    bool
	LimitBytes int64
}

// Files lists the kept files in the Studio store.
type Files interface {
	AddMedia(ctx context.Context, now time.Time, it Item) (Item, error)
	Media(ctx context.Context, id int64) (Item, error)
	ListMedia(ctx context.Context, limit int) ([]Item, error)
	DeleteMedia(ctx context.Context, id int64) (bool, error)
	MediaShaCount(ctx context.Context, sha string) (int64, error)
}

// Choices keeps the parent's settings and adds up what the files use.
type Choices interface {
	MediaBytes(ctx context.Context) (int64, error)
	MediaSettings(ctx context.Context) (Settings, bool, error)
	SaveMediaSettings(ctx context.Context, s Settings) error
}

// Store is the Studio store's part in kept files.
type Store interface {
	Files
	Choices
}

// Options build a Service. Available false is the deployment's switch off (STUDIO_MEDIA=off).
type Options struct {
	Dir       string
	Store     Store
	Now       func() time.Time
	Available bool
}

// Service keeps the files.
type Service struct {
	opts Options
	mu   sync.Mutex // one save at a time, so the limit holds
}

func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Now == nil || (opts.Available && opts.Dir == "") {
		return nil, errors.New("media dependencies are required")
	}
	if opts.Available {
		if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
			return nil, err
		}
	}
	return &Service{opts: opts}, nil
}

// Available reports whether the deployment allows kept files at all.
func (s *Service) Available() bool { return s.opts.Available }

// Settings are on with no limit until the parent changes them,
// and off whatever they say when the deployment turns the store off.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	if !s.opts.Available {
		return Settings{}, nil
	}
	set, found, err := s.opts.Store.MediaSettings(ctx)
	if err != nil || !found {
		return Settings{Enabled: true}, err
	}
	return set, nil
}

func (s *Service) SaveSettings(ctx context.Context, set Settings) error {
	if !s.opts.Available {
		return ErrDisabled
	}
	if set.LimitBytes < 0 {
		return ErrInvalid
	}
	return s.opts.Store.SaveMediaSettings(ctx, set)
}

// Usage is the bytes kept, each file counted once.
func (s *Service) Usage(ctx context.Context) (int64, error) { return s.opts.Store.MediaBytes(ctx) }

func (s *Service) List(ctx context.Context) ([]Item, error) {
	return s.opts.Store.ListMedia(ctx, listLimit)
}

// Save keeps one file read from r. A file already kept (same kind and content) is not
// kept twice; its use time moves on. It is refused when the store is off, the file is not
// of the kind, or keeping it would pass the limit.
func (s *Service) Save(ctx context.Context, kind, name, contentType string, r io.Reader) (Item, error) {
	if kind == KindPicture || kind == KindCover { // a picture is what its bytes say, never the label
		buffered := bufio.NewReaderSize(r, 512)
		head, _ := buffered.Peek(512)
		contentType, r = http.DetectContentType(head), buffered
	}
	name, max, err := checkFile(kind, name, contentType)
	if err != nil {
		return Item{}, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return Item{}, err
	}
	if !set.Enabled {
		return Item{}, ErrDisabled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	room := int64(max)
	if set.LimitBytes > 0 {
		used, err := s.Usage(ctx)
		if err != nil {
			return Item{}, err
		}
		room = min(room, set.LimitBytes-used)
		if room <= 0 {
			return Item{}, ErrFull
		}
	}
	sha, size, err := s.write(ctx, r, room, set.LimitBytes > 0 && room < int64(max))
	// The originals volume can fill before the family's configured limit.
	if volumeFull(err) {
		return Item{}, ErrFull
	}
	if err != nil {
		return Item{}, err
	}
	return s.opts.Store.AddMedia(ctx, s.opts.Now(), Item{Kind: kind, Name: name, ContentType: contentType, Bytes: size, SHA256: sha})
}

// write copies r into the folder under its hash. More than room bytes is refused, as full
// when the limit set room, as invalid when the kind's own size did.
func (s *Service) write(ctx context.Context, r io.Reader, room int64, limited bool) (string, int64, error) {
	tmp, err := os.CreateTemp(s.opts.Dir, ".upload-*")
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(r, room+1))
	switch {
	case err != nil:
		return "", 0, err
	case n == 0:
		return "", 0, ErrInvalid
	case n > room && limited:
		return "", 0, ErrFull
	case n > room:
		return "", 0, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, err
	}
	if err := tmp.Close(); err != nil {
		return "", 0, err
	}
	sha := hex.EncodeToString(hash.Sum(nil))
	if err := os.Rename(tmp.Name(), s.path(sha)); err != nil {
		return "", 0, err
	}
	return sha, n, nil
}

// Open is one kept file to read, and what it is. The caller closes it.
func (s *Service) Open(ctx context.Context, id int64) (*os.File, Item, error) {
	if !s.opts.Available {
		return nil, Item{}, ErrDisabled
	}
	it, err := s.opts.Store.Media(ctx, id)
	if err != nil {
		return nil, Item{}, err
	}
	f, err := os.Open(s.path(it.SHA256))
	if errors.Is(err, os.ErrNotExist) {
		return nil, Item{}, ErrNotFound
	}
	return f, it, err
}

// Delete forgets a file, and removes it from disk once nothing lists its content.
func (s *Service) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, err := s.opts.Store.Media(ctx, id)
	if err != nil {
		return err
	}
	if ok, err := s.opts.Store.DeleteMedia(ctx, id); err != nil || !ok {
		return errors.Join(err, ErrNotFound)
	}
	left, err := s.opts.Store.MediaShaCount(ctx, it.SHA256)
	if err != nil || left > 0 || !s.opts.Available {
		return err
	}
	if err := os.Remove(s.path(it.SHA256)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Service) path(sha string) string { return filepath.Join(s.opts.Dir, sha) }

// checkFile tidies the name and checks the kind and content type, answering the kind's
// size limit.
func checkFile(kind, name, contentType string) (string, int, error) {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if !utf8.ValidString(name) || name == "" || name == "." || name == "/" {
		name = kind
	}
	if r := []rune(name); len(r) > maxName {
		name = string(r[:maxName])
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	switch {
	case kind == KindAudio && slices.Contains(audioTypes(), ct):
		return name, maxAudioBytes, nil
	case (kind == KindPicture || kind == KindCover) && slices.Contains(pictureTypes(), ct):
		return name, maxPictureBytes, nil
	}
	return "", 0, fmt.Errorf("%w: %s %q", ErrInvalid, kind, ct)
}

func audioTypes() []string {
	return []string{"audio/mpeg", "audio/mp3", "audio/mp4", "audio/x-m4a", "audio/m4a", "audio/aac", "audio/wav", "audio/x-wav", "audio/wave",
		"audio/ogg", "audio/opus", "audio/flac", "audio/x-flac", "audio/webm"}
}

func pictureTypes() []string { return []string{"image/png", "image/jpeg", "image/gif", "image/webp"} }
