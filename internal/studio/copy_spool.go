package studio

import (
	"context"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"kitandbard/internal/services"
)

// The copy spool: DATA_DIR/copy-spool/<job>/, holding the originals a job needs and
// each piece between being made and reaching Yoto, and a file fetched from a web address
// until it is all here. Nothing else is ever written there, and only job folders
// are removed.

// original is one of a job's originals on disk. mu is held while it is fetched, so two
// pieces of the same original fetch it once.
type original struct {
	mu    sync.Mutex
	path  string
	size  int64
	ready bool // guarded by mu
}

func (s *Service) spoolPath(job, name string) string {
	return filepath.Join(s.opts.SpoolDir, job, name)
}

// isJobFolder reports whether a name is one this service gives a job's folder.
func isJobFolder(name string) bool {
	raw, err := hex.DecodeString(name)
	return err == nil && len(raw) == 12
}

func (s *Service) removeSpool(job string) {
	if s.opts.SpoolDir != "" && isJobFolder(job) {
		_ = os.RemoveAll(filepath.Join(s.opts.SpoolDir, job))
	}
}

// clearSpool removes what a crash left: every job folder in the spool.
func (s *Service) clearSpool() {
	if s.opts.SpoolDir == "" {
		return
	}
	entries, err := os.ReadDir(s.opts.SpoolDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			s.removeSpool(entry.Name())
		}
	}
}

// originalPath has an original of the job on disk, fetching it the first time, and answers
// its path or a failure code.
func (s *Service) originalPath(ctx context.Context, job *copyJob, id string) (string, string) {
	if job.req.Media > 0 {
		return s.keptPath(job)
	}
	s.mu.Lock()
	o := job.spooled[id]
	if o == nil {
		o = &original{path: s.spoolPath(job.id, "original-"+id)}
		job.spooled[id] = o
	}
	i := slices.IndexFunc(job.files, func(f services.File) bool { return f.ID == id })
	var file services.File
	if i >= 0 {
		file = job.files[i]
	}
	s.mu.Unlock()
	if i < 0 {
		return "", FailChanged
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ready {
		return o.path, ""
	}
	if failure := s.reserve(ctx, file.Size); failure != "" {
		return "", failure
	}
	failure := s.fetchOriginal(ctx, job.req, file, o.path)
	if failure != "" {
		s.release(file.Size)
		return "", failure
	}
	o.size, o.ready = file.Size, true
	return o.path, ""
}

// keptPath is where a job's kept file lies. It is read in place: it never enters the spool,
// so nothing here removes it.
func (s *Service) keptPath(job *copyJob) (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job.kept.Path == "" {
		return "", FailKeptGone
	}
	return job.kept.Path, ""
}

// reserve takes room in the spool for an original, waiting while others fill it. One larger
// than the whole spool fails at once.
func (s *Service) reserve(ctx context.Context, size int64) string {
	if size > s.opts.SpoolLimit {
		return FailSpoolFull
	}
	for {
		s.mu.Lock()
		if s.spoolUsed+size <= s.opts.SpoolLimit {
			s.spoolUsed += size
			s.mu.Unlock()
			return ""
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return FailCancelled
		case <-time.After(s.opts.Poll * 50):
		}
	}
}

func (s *Service) release(size int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spoolUsed = max(0, s.spoolUsed-size)
}

// fetchOriginal saves one original whole: room on the disk first, then the body, refused
// when it is not the size and tag the list gave or ends short of its stated length.
func (s *Service) fetchOriginal(ctx context.Context, req CopyRequest, file services.File, path string) string {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return FailSpool
	}
	if free, ok := s.opts.FreeSpace(filepath.Dir(path)); ok && free < file.Size+spoolMargin {
		return FailNoSpace
	}
	// The service may have let go of the file since it was listed, and get it again.
	body, err := whenPrepared(ctx, s.fetchWait(), func() {}, func() (services.FileBody, error) {
		return s.opts.Files.OpenFile(ctx, req.Service, req.Item, file.ID, "")
	})
	if err != nil {
		return copyFailure(err)
	}
	defer func() { _ = body.Close() }()
	if (body.ETag != "" && body.ETag != file.ETag) || body.Length != file.Size {
		return FailChanged
	}
	failure := writeSpool(path, body, file.Size)
	if failure == "" && fileSize(path) != file.Size {
		failure = FailShort
	}
	if failure != "" {
		_ = os.Remove(path)
	}
	return failure
}

// dropOriginals removes the originals no unfinished piece of the job needs. A failed piece
// still needs its originals, for Try again.
func (s *Service) dropOriginals(job *copyJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	needed := map[string]bool{}
	for _, piece := range job.pieces {
		if piece.view.State != PieceReady && piece.plan != nil {
			for _, seg := range piece.plan.Segments {
				needed[seg.File] = true
			}
		}
	}
	for id, o := range job.spooled {
		if !needed[id] && o.mu.TryLock() {
			s.dropLocked(job, id, o)
			o.mu.Unlock()
		}
	}
}

// dropOriginalsLocked forgets every original of a job; the caller holds mu and removes the
// folder.
func (s *Service) dropOriginalsLocked(job *copyJob) {
	for id, o := range job.spooled {
		if o.mu.TryLock() {
			s.dropLocked(job, id, o)
			o.mu.Unlock()
		}
	}
}

// dropLocked removes one original; the caller holds mu and o.mu.
func (s *Service) dropLocked(job *copyJob, id string, o *original) {
	if o.ready {
		_ = os.Remove(o.path)
		s.spoolUsed = max(0, s.spoolUsed-o.size)
	}
	delete(job.spooled, id)
}

// writeSpool copies a body to its file, at most limit bytes.
func writeSpool(path string, body io.Reader, limit int64) string {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return FailSpool
	}
	n, copyErr := io.Copy(file, io.LimitReader(body, limit+1))
	closeErr := file.Close()
	switch {
	case n > limit:
		return FailChanged
	case copyErr != nil:
		return FailShort // the service stopped sending part way
	case closeErr != nil:
		return FailSpool
	}
	return ""
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}
