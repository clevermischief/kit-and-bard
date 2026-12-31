// Package backup builds the Settings backup download: a plain ZIP, or a 7z encrypted
// with the parent's password by the official 7-Zip program. Each file is built on request,
// hashed, kept for one download for a short time, and then deleted.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kitandbard/internal/storage"
)

// Lifetime is how long a built file waits for its one download.
const Lifetime = 15 * time.Minute

var (
	ErrUnavailable  = errors.New("backup_unavailable")
	ErrNoEncryption = errors.New("backup_encryption_unavailable")
	ErrFileName     = errors.New("invalid_file_name")
	ErrNotFound     = errors.New("backup_not_found")
)

// Copier writes scrubbed database copies (storage.Runtime).
type Copier interface {
	Backup(ctx context.Context, dir string, opts storage.BackupOptions) ([]string, error)
}

type Options struct {
	Copier         Copier
	DataDir        string
	StudioMediaDir string // Empty when Studio or its file store is disabled.
	KeyPath        string
	SevenZip       string // the 7-Zip program; "" offers only the plain ZIP
	Now            func() time.Time
	Zone           func() *time.Location
	Random         io.Reader
	Logger         *slog.Logger
	// Household names the file when the household has a name; "" leaves it out.
	Household func() string
}

// Spec is the backup the parent asked for.
type Spec struct {
	Encrypted bool     `json:"encrypted"`
	Password  Password `json:"password"`
	HideNames bool     `json:"hide_names"`
	FileName  string   `json:"file_name"`
}

func (Spec) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Ready describes a built file. Token fetches it once.
type Ready struct {
	Token     string `json:"token"`
	FileName  string `json:"file_name"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Encrypted bool   `json:"encrypted"`
	ExpiresAt int64  `json:"expires_at"`
}

// Offer is what Settings shows before building.
type Offer struct {
	StudioMedia bool   `json:"studio_media"`
	Encryption  bool   `json:"encryption"`
	DefaultName string `json:"default_name"`
	MinPassword int    `json:"min_password"`
	MaxPassword int    `json:"max_password"`
}

// Service keeps at most one built file; building another replaces it.
type Service struct {
	opts    Options
	mu      sync.Mutex
	pending *pending
}

type pending struct {
	Ready
	path    string
	expires time.Time
}

func New(opts Options) (*Service, error) {
	if opts.Copier == nil || opts.DataDir == "" || opts.KeyPath == "" || opts.Now == nil || opts.Zone == nil || opts.Random == nil || opts.Logger == nil {
		return nil, errors.New("backup needs a copier, the data directory, the key path, a clock, a timezone, randomness and a logger")
	}
	s := &Service{opts: opts}
	// Nothing built before a restart can still be fetched.
	return s, os.RemoveAll(s.work())
}

func (s *Service) work() string { return filepath.Join(s.opts.DataDir, "backups", "download") }

func (s *Service) Offer() Offer {
	return Offer{StudioMedia: s.opts.StudioMediaDir != "", Encryption: s.opts.SevenZip != "", DefaultName: s.defaultName(), MinPassword: MinPassword, MaxPassword: MaxPassword}
}

// Build makes the file the parent asked for and returns its hash. The previous file, if any,
// is deleted first.
func (s *Service) Build(ctx context.Context, req Spec) (Ready, error) {
	name, err := fileName(req.FileName, req.Encrypted)
	if err != nil {
		return Ready{}, err
	}
	if req.Encrypted {
		if s.opts.SevenZip == "" {
			return Ready{}, ErrNoEncryption
		}
		if err := req.Password.Check(); err != nil {
			return Ready{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropLocked()
	token, err := s.token()
	if err != nil {
		return Ready{}, err
	}
	if err := os.MkdirAll(s.work(), 0o700); err != nil {
		return Ready{}, err
	}
	out := filepath.Join(s.work(), token+extension(req.Encrypted))
	if err := s.write(ctx, req, out); err != nil {
		return Ready{}, errors.Join(err, removeQuiet(out))
	}
	sum, size, err := hashFile(ctx, out)
	if err != nil {
		return Ready{}, errors.Join(err, removeQuiet(out))
	}
	expires := s.opts.Now().Add(Lifetime)
	s.pending = &pending{Ready: Ready{Token: token, FileName: name, Size: size, SHA256: sum, Encrypted: req.Encrypted, ExpiresAt: expires.UnixMilli()}, path: out, expires: expires}
	return s.pending.Ready, nil
}

// Take hands over the built file once; the caller passes it to Done after serving it.
func (s *Service) Take(token string) (*os.File, Ready, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	if p == nil || token == "" || p.Token != token {
		return nil, Ready{}, ErrNotFound
	}
	if s.opts.Now().After(p.expires) {
		s.dropLocked()
		return nil, Ready{}, ErrNotFound
	}
	s.pending = nil
	f, err := os.Open(p.path)
	if err != nil {
		return nil, Ready{}, errors.Join(err, removeQuiet(p.path))
	}
	return f, p.Ready, nil
}

// Done deletes a file after it was served.
func (s *Service) Done(f *os.File) error {
	return errors.Join(f.Close(), removeQuiet(f.Name()))
}

func (s *Service) dropLocked() {
	if s.pending != nil {
		if err := removeQuiet(s.pending.path); err != nil {
			s.opts.Logger.Warn("old backup file not removed")
		}
		s.pending = nil
	}
}

func (s *Service) token() (string, error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(s.opts.Random, raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

type cancelReader struct {
	ctx context.Context
	src io.Reader
}

func (r cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func hashFile(ctx context.Context, path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	size, err := io.Copy(h, cancelReader{ctx, f})
	if err := errors.Join(err, f.Close()); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

func removeQuiet(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
