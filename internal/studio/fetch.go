package studio

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"kitandbard/internal/webfile"
)

// Fetching a file from a web address into Studio files. The parent names one file;
// the server asks for it through a client that never calls this server itself
// (internal/webfile) and says how far it has got. The file arrives in the spool, in the
// fetch's own folder, and goes into Studio files once it is all here: Studio files take
// one file at a time, and a slow site must not make a parent's own files wait. The folder
// is removed however the fetch ends. The address is kept only while the fetch runs, and
// only its host is ever logged: an address may carry a key.

// Fetch states.
const (
	FetchWaiting  = "waiting"  // behind another fetch
	FetchFetching = "fetching" // being asked for or arriving
	FetchReady    = "ready"    // kept in Studio files
	FetchFailed   = "failed"
)

// Fetch failure codes, which the web app translates.
const (
	FetchFailInvalid   = "fetch_invalid"   // not an address a file is fetched from
	FetchFailBlocked   = "fetch_blocked"   // the address leads to this server or another place it never calls
	FetchFailRefused   = "fetch_refused"   // the site answered with anything but the file
	FetchFailNotAudio  = "fetch_not_audio" // a page, a feed or another kind of file
	FetchFailStream    = "fetch_stream"    // a live stream, which is not a file
	FetchFailTooBig    = "fetch_too_big"   // bigger than Studio files keeps
	FetchFailStalled   = "fetch_stalled"   // the site stopped sending, or took too long
	FetchFailFailed    = "fetch_failed"    // the site could not be reached
	FetchFailCancelled = "fetch_cancelled" // the parent stopped it, or the server stopped
	FetchFailOff       = "media_off"       // Studio files are turned off
	FetchFailFull      = "media_full"      // Studio files have no room for it
	FetchFailKeep      = "fetch_keep"      // the file could not be written here
)

const (
	maxFetches        = 4 // waiting or running at once
	defaultFetchWait  = time.Hour
	maxFetchedAddress = 2048
)

var (
	// ErrNoFetch means this server does not fetch files: it has no Studio files to keep
	// them in, or none are being kept now.
	ErrNoFetch = errors.New("fetching unavailable")
	// ErrFetchBusy means as many fetches as are followed at once are under way.
	ErrFetchBusy = errors.New("too many fetches")
	// ErrFetchUnknown means no fetch of that id is followed, as after a restart.
	ErrFetchUnknown = errors.New("fetch unknown")
	// ErrKeepOff and ErrKeepFull are a FileKeeper's refusals: Studio files are turned off,
	// or have no room.
	ErrKeepOff  = errors.New("studio files are off")
	ErrKeepFull = errors.New("studio files are full")
)

// WebFiles opens the file at a web address (internal/webfile).
type WebFiles interface {
	// Valid reports whether a file may be asked for at the address at all.
	Valid(address string) bool
	Open(ctx context.Context, address string) (*webfile.File, error)
}

// FileKeeper keeps a fetched file in Studio files and answers its id there.
type FileKeeper interface {
	Keeping(ctx context.Context) bool
	KeepAudio(ctx context.Context, name, contentType string, r io.Reader) (int64, error)
}

// FetchJob is one fetch as the page follows it.
type FetchJob struct {
	ID       string
	State    string
	Name     string // the file's name, once the site has answered
	Received int64  // bytes kept so far
	Total    int64  // as the site states it; -1 when it does not, 0 before it answers
	Media    int64  // the file's id in Studio files, once ready
	Error    string // a failure code
}

type fetchJob struct {
	view      FetchJob
	address   string
	cancel    context.CancelFunc // stops it once it runs
	cancelled bool               // the parent stopped it
	finished  time.Time
}

// FetchOffered reports whether a file can be fetched and kept now.
func (s *Service) FetchOffered(ctx context.Context) bool {
	return s.opts.Web != nil && s.opts.Keeper != nil && s.opts.SpoolDir != "" && s.opts.Keeper.Keeping(ctx)
}

// StartFetch starts fetching the file at an address; Run does the work, one at a time.
func (s *Service) StartFetch(ctx context.Context, address string) (FetchJob, error) {
	if !s.FetchOffered(ctx) {
		return FetchJob{}, ErrNoFetch
	}
	if len(address) > maxFetchedAddress || !s.opts.Web.Valid(address) {
		return FetchJob{}, ErrInvalid
	}
	id, err := newJobID()
	if err != nil {
		return FetchJob{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneFetches(s.opts.Now())
	unfinished := 0
	for _, job := range s.fetches {
		if job.finished.IsZero() {
			unfinished++
		}
	}
	if unfinished >= maxFetches {
		return FetchJob{}, ErrFetchBusy
	}
	job := &fetchJob{view: FetchJob{ID: id, State: FetchWaiting}, address: address}
	select {
	case s.fetchJobs <- job:
	default:
		return FetchJob{}, ErrFetchBusy
	}
	s.fetches[id] = job
	return job.view, nil
}

// pruneFetches forgets fetches that ended more than keepFor ago. The caller holds mu.
func (s *Service) pruneFetches(now time.Time) {
	for id, job := range s.fetches {
		if !job.finished.IsZero() && now.Sub(job.finished) > keepFor {
			delete(s.fetches, id)
		}
	}
}

// FetchJob answers how a fetch stands.
func (s *Service) FetchJob(id string) (FetchJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.fetches[id]
	if !ok {
		return FetchJob{}, ErrFetchUnknown
	}
	return job.view, nil
}

// CancelFetch stops a fetch that has not ended. What arrived is not kept.
func (s *Service) CancelFetch(id string) (FetchJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.fetches[id]
	if !ok {
		return FetchJob{}, ErrFetchUnknown
	}
	if job.finished.IsZero() {
		job.cancelled = true
		if job.cancel != nil {
			job.cancel()
		}
	}
	return job.view, nil
}

// runFetch fetches one file and keeps it, after any fetch ahead of it.
func (s *Service) runFetch(ctx context.Context, job *fetchJob) {
	ctx, cancel := context.WithTimeout(ctx, s.opts.FetchWait)
	defer cancel()
	s.mu.Lock()
	job.cancel = cancel
	stopped := job.cancelled
	s.mu.Unlock()
	if stopped {
		s.endFetch(ctx, job, 0, context.Canceled)
		return
	}
	select {
	case s.fetchSlot <- struct{}{}:
		defer func() { <-s.fetchSlot }()
	case <-ctx.Done():
		s.endFetch(ctx, job, 0, ctx.Err())
		return
	}
	s.fetchView(job, func(v *FetchJob) { v.State = FetchFetching })
	file, err := s.opts.Web.Open(ctx, job.address)
	if err != nil {
		s.endFetch(ctx, job, 0, err)
		return
	}
	defer func() { _ = file.Body.Close() }()
	s.fetchView(job, func(v *FetchJob) { v.Name, v.Total = file.Name, file.Size })
	media, err := s.keepArrived(ctx, job, file)
	s.endFetch(ctx, job, media, err)
}

// keepArrived has the whole file arrive in the fetch's spool folder and gives it to Studio
// files. The folder is gone before the fetch is said to have ended.
func (s *Service) keepArrived(ctx context.Context, job *fetchJob, file *webfile.File) (int64, error) {
	defer s.removeSpool(job.view.ID)
	arrived, err := s.arrive(job, file.Body)
	if err != nil {
		return 0, err
	}
	defer func() { _ = arrived.Close() }()
	return s.opts.Keeper.KeepAudio(ctx, file.Name, file.ContentType, arrived)
}

// arrive writes a file into the fetch's spool folder as its site sends it, counting what
// has come, and answers the whole file ready to be read from its start.
func (s *Service) arrive(job *fetchJob, body io.Reader) (*os.File, error) {
	path := s.spoolPath(job.view.ID, "fetched")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	counted := &countingReader{r: body, add: func(n int) { s.fetchView(job, func(v *FetchJob) { v.Received += int64(n) }) }}
	if _, err = io.Copy(out, counted); err == nil {
		_, err = out.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = out.Close()
		return nil, err
	}
	return out, nil
}

func (s *Service) fetchView(job *fetchJob, change func(v *FetchJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&job.view)
}

// endFetch logs how a fetch ended, with the site's host alone, and then records it: once
// a fetch reads as ended, nothing more is done for it.
func (s *Service) endFetch(ctx context.Context, job *fetchJob, media int64, err error) {
	s.mu.Lock()
	code, received := "", job.view.Received
	if err != nil {
		code = fetchFailure(job.cancelled, err)
	}
	s.mu.Unlock()
	host := ""
	if u, parseErr := url.Parse(job.address); parseErr == nil {
		host = u.Hostname()
	}
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: a file was not fetched from a web address", "host", host, "code", code, "bytes", received)
	} else {
		s.opts.Logger.InfoContext(ctx, "studio: fetched a file from a web address", "host", host, "bytes", received)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	job.finished = s.opts.Now()
	if err != nil {
		job.view.State, job.view.Error = FetchFailed, code
		return
	}
	job.view.State, job.view.Media = FetchReady, media
}

// fetchFailure is the code for why a fetch ended without the file.
func fetchFailure(cancelled bool, err error) string {
	switch {
	case cancelled, errors.Is(err, context.Canceled):
		return FetchFailCancelled
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, webfile.ErrStalled):
		return FetchFailStalled
	case errors.Is(err, webfile.ErrBlocked):
		return FetchFailBlocked
	case errors.Is(err, webfile.ErrInvalid):
		return FetchFailInvalid
	case errors.Is(err, webfile.ErrRefused):
		return FetchFailRefused
	case errors.Is(err, webfile.ErrNotAudio):
		return FetchFailNotAudio
	case errors.Is(err, webfile.ErrStream):
		return FetchFailStream
	case errors.Is(err, webfile.ErrTooBig):
		return FetchFailTooBig
	case errors.Is(err, webfile.ErrFailed):
		return FetchFailFailed
	case errors.Is(err, ErrKeepOff):
		return FetchFailOff
	case errors.Is(err, ErrKeepFull):
		return FetchFailFull
	}
	return FetchFailKeep
}

// countingReader tells add how many bytes each read gave.
type countingReader struct {
	r   io.Reader
	add func(n int)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.add(n)
	}
	return n, err
}
