package studio

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kitandbard/internal/builder"
	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

const (
	maxUploads = 256            // followed at once, finished ones included
	maxPolling = 4              // transcodes checked at the same time
	keepFor    = 24 * time.Hour // a finished upload stays answerable this long
)

// Upload states.
const (
	UploadTranscoding = "transcoding"
	UploadReady       = "ready"
	UploadFailed      = "failed"
)

// Upload failure codes, which the web app translates.
const (
	FailTimeout       = "transcode_timeout"
	FailNoFormat      = "audio_format_missing" // Yoto gave no format; never guessed
	FailSignIn        = "sign_in_required"
	FailTranscodeLost = "transcode_failed" // Yoto kept answering with errors
)

var uploadIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Upload is what the page sees of one file it has sent to Yoto.
type Upload struct {
	ID    string
	Title string // from the file name; "" when the page must ask for one
	State string
	Audio *builder.AudioRef
	Error string
}

type uploadEntry struct {
	upload   Upload
	finished time.Time
}

type uploadJob struct {
	id       string
	title    string // kept with the reusable audio
	loudnorm bool
}

// ValidUploadID reports whether id can be a Yoto upload ID.
func ValidUploadID(id string) bool { return uploadIDPattern.MatchString(id) }

// Slot asks Yoto for an upload URL. The browser PUTs the file to it directly.
func (s *Service) Slot(ctx context.Context) (yoto.UploadSlot, error) {
	return s.opts.Yoto.UploadSlot(ctx)
}

// Sent records that the browser has finished uploading, and the server waits for the
// transcode from then on, so the tab may close. Sending again is harmless: a known
// upload is answered as it stands, and a failed or forgotten one (after a restart) is
// followed again. The title comes from the file name.
func (s *Service) Sent(id, filename string, loudnorm bool) (Upload, error) {
	if !ValidUploadID(id) {
		return Upload{}, ErrInvalid
	}
	title := trackTitle(builder.TitleFromFilename(filename))
	job := uploadJob{id: id, title: title, loudnorm: loudnorm}
	if job.title == "" {
		job.title = trackTitle(filename)
	}
	return s.track(job, title)
}

// follow waits for the transcode of a file this server sent itself, a copied piece,
// as it waits for one the browser sent.
func (s *Service) follow(job uploadJob) error {
	if !ValidUploadID(job.id) {
		return ErrInvalid
	}
	_, err := s.track(job, job.title)
	return err
}

// track starts following an upload, or answers one already followed as it stands. title is
// what the page is told the file is called.
func (s *Service) track(job uploadJob, title string) (Upload, error) {
	now := s.opts.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.uploads[job.id]; e != nil && e.upload.State != UploadFailed {
		return e.upload, nil
	}
	s.prune(now)
	if len(s.uploads) >= maxUploads {
		return Upload{}, ErrBusy
	}
	select {
	case s.jobs <- job:
	default:
		return Upload{}, ErrBusy
	}
	e := &uploadEntry{upload: Upload{ID: job.id, Title: title, State: UploadTranscoding}}
	s.uploads[job.id] = e
	return e.upload, nil
}

// UploadState answers how an upload stands; false when the service does not know it.
func (s *Service) UploadState(id string) (Upload, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.uploads[id]
	if e == nil {
		return Upload{}, false
	}
	return e.upload, true
}

// prune forgets uploads that finished more than keepFor ago. The caller holds mu.
func (s *Service) prune(now time.Time) {
	for id, e := range s.uploads {
		if e.upload.State != UploadTranscoding && now.Sub(e.finished) > keepFor {
			delete(s.uploads, id)
		}
	}
}

// Run follows sent uploads until ctx ends, a few at a time, runs copy jobs, fetches
// files from web addresses and reads the household's own cards into the reuse store
// when asked, starting with one read. It first clears what a crash left in the copy
// spool.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	slots := make(chan struct{}, maxPolling)
	s.RefreshIndex(false)
	s.clearSpool()
	s.addSoon() // a draft that was ready when the server stopped
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.addJobs:
			wg.Go(func() { s.addReady(reqid.Job(ctx, "studio-add")) })
		case <-s.indexJobs:
			wg.Go(func() { s.index(reqid.Job(ctx, "studio-index")) })
		case job := <-s.copyJobs:
			wg.Go(func() { s.runCopy(reqid.Job(ctx, "studio-copy"), job) })
		case job := <-s.fetchJobs:
			wg.Go(func() { s.runFetch(reqid.Job(ctx, "studio-fetch"), job) })
		case job := <-s.jobs:
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			wg.Go(func() {
				defer func() { <-slots }()
				s.await(reqid.Job(ctx, "studio-upload"), job)
			})
		}
	}
}

// await polls Yoto until the upload is transcoded, then keeps its reference for reuse.
// A failed check is retried until the deadline: Yoto answers 4xx for an upload it has
// not seen yet.
func (s *Service) await(ctx context.Context, job uploadJob) {
	deadline := s.opts.Now().Add(s.opts.Wait)
	for {
		tc, ready, err := s.opts.Yoto.Transcoded(ctx, job.id, job.loudnorm)
		switch {
		case errors.Is(err, yoto.ErrSignInRequired):
			s.finish(job.id, nil, FailSignIn)
			return
		case err == nil && ready:
			s.transcoded(ctx, job, tc)
			return
		case err != nil && ctx.Err() == nil:
			s.opts.Logger.DebugContext(ctx, "studio: transcode check", "err", err)
		}
		if !s.opts.Now().Before(deadline) {
			failure := FailTimeout
			if err != nil {
				failure = FailTranscodeLost
			}
			s.finish(job.id, nil, failure)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.opts.Poll):
		}
	}
}

func (s *Service) transcoded(ctx context.Context, job uploadJob, tc yoto.Transcode) {
	if strings.TrimSpace(tc.Info.Format) == "" {
		s.finish(job.id, nil, FailNoFormat)
		return
	}
	ref := builder.AudioRef{SHA256: tc.SHA256, Format: tc.Info.Format, Channels: tc.Info.ChannelsWord(),
		Duration: tc.Info.Duration, FileSize: tc.Info.FileSize, Loudnorm: job.loudnorm}
	if err := s.opts.Store.SaveAudio(ctx, Audio{AudioRef: ref, Title: job.title, Source: "upload", AddedAt: s.opts.Now()}); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: save reusable audio", "err", err) // the draft still gets the reference
	}
	s.finish(job.id, &ref, "")
}

func (s *Service) finish(id string, ref *builder.AudioRef, failure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.uploads[id]
	if e == nil {
		return
	}
	e.finished = s.opts.Now()
	if ref != nil {
		e.upload.State, e.upload.Audio = UploadReady, ref
		s.addSoon()
		return
	}
	e.upload.State, e.upload.Error = UploadFailed, failure
}

// trackTitle bounds the title kept with reusable audio.
func trackTitle(title string) string {
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > builder.TitleMax {
		title = string([]rune(title)[:builder.TitleMax])
	}
	return title
}
