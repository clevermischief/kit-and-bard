package studio

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/services"
)

// copyJob is one title being copied. Jobs live in memory: after a restart the page finds
// the job unknown and offers Try again on its unfinished pieces; finished ones are in the
// draft or, through the reuse by tag, come back at once.
type copyJob struct {
	id       string
	req      CopyRequest
	pieces   []*copyPiece // guarded by Service.mu
	cancel   context.CancelFunc
	finished time.Time // when the last piece stopped; guarded by Service.mu
	retries  chan *copyPiece
	files    []services.File      // the title's originals as last read; guarded by Service.mu
	spooled  map[string]*original // originals on disk by file id; guarded by Service.mu
	kept     KeptAudio            // the kept file a job with Media is made from; guarded by Service.mu
}

// copyPiece is one piece's progress. plan is filled once the title's originals are read.
type copyPiece struct {
	view CopyPiece
	plan *audiocut.Piece
}

func newJobID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// copying reports whether the service can copy: it needs the services reader, a spool
// folder and a way to send a file to Yoto.
func (s *Service) copying() bool {
	return s.opts.Files != nil && s.opts.Putter != nil && s.opts.SpoolDir != ""
}

// Plan lays a title's originals out as pieces for a layout within Yoto's limits. A
// read: nothing is fetched or uploaded.
func (s *Service) Plan(ctx context.Context, service int64, item, layout string, target int) (Plan, error) {
	if !s.copying() {
		return Plan{}, ErrNoCopy
	}
	files, err := s.opts.Files.TitleFiles(ctx, service, item, "")
	if err != nil {
		return Plan{}, err
	}
	pieces, err := s.cutPlan(files, layout, target, 0)
	return Plan{Layout: layout, Pieces: pieces}, err
}

// cutPlan plans the originals with Kit & Bard's own cutter, for pieces played
// at tempo hundredths of the recorded speed (0 as recorded).
func (s *Service) cutPlan(files services.Files, layout string, target, tempo int) ([]audiocut.Piece, error) {
	originals := make([]audiocut.File, 0, len(files.Files))
	for _, f := range files.Files {
		originals = append(originals, audiocut.File{ID: f.ID, ContentType: f.ContentType, Size: f.Size, Seconds: f.Seconds, Start: f.Start, ETag: f.ETag})
	}
	chapters := make([]audiocut.Chapter, 0, len(files.Chapters))
	for _, ch := range files.Chapters {
		chapters = append(chapters, audiocut.Chapter{Number: ch.Number, Title: ch.Title, Start: ch.Start, Seconds: ch.Seconds})
	}
	lim := audiocut.Limits{TrackSeconds: s.limits.TrackSeconds, TrackBytes: s.limits.UploadBytes}
	pieces, err := audiocut.Plan(audiocut.Request{Files: originals, Chapters: chapters, Layout: layout, Target: float64(target), Limits: lim, FFmpeg: s.opts.FFmpeg != nil, Tempo: tempoOf(tempo)})
	switch {
	case errors.Is(err, audiocut.ErrNeedsFFmpeg):
		return nil, ErrNeedsFFmpeg
	case err != nil:
		return nil, ErrInvalid
	case len(pieces) > maxCopyPieces:
		return nil, ErrInvalid
	}
	return pieces, nil
}

// StartCopy starts copying the pieces of a title the page planned; Run does the work, so
// the page may close. The plan is read again by the job: the page names pieces by id only.
func (s *Service) StartCopy(req CopyRequest) (CopyJob, error) {
	if req.Media > 0 && !s.Fitting() {
		return CopyJob{}, ErrNoFit
	}
	if req.Media <= 0 && !s.copying() {
		return CopyJob{}, ErrNoCopy
	}
	if !validCopyRequest(req) {
		return CopyJob{}, ErrInvalid
	}
	id, err := newJobID()
	if err != nil {
		return CopyJob{}, err
	}
	job := &copyJob{id: id, req: req, retries: make(chan *copyPiece, maxCopyPieces), spooled: map[string]*original{}}
	for i, piece := range req.Pieces {
		job.pieces = append(job.pieces, &copyPiece{view: CopyPiece{ID: piece, Number: i + 1, State: PieceWaiting}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneCopies(s.opts.Now())
	if len(s.copies) >= maxCopyJobs {
		return CopyJob{}, ErrBusy
	}
	select {
	case s.copyJobs <- job:
	default:
		return CopyJob{}, ErrBusy
	}
	s.copies[id] = job
	return job.viewLocked(), nil
}

// validCopySource reports whether a request names one source: a title at a connected
// service, as recorded, or a file kept in Studio files at a speed that is offered.
func validCopySource(req CopyRequest) bool {
	if req.Media != 0 {
		return req.Media >= 1 && req.Service == 0 && req.Item == "" && validTempo(req.Tempo)
	}
	return req.Service >= 1 && validPieceID(req.Item) && req.Tempo == 0
}

func validCopyRequest(req CopyRequest) bool {
	if !validCopySource(req) || len(req.Pieces) == 0 || len(req.Pieces) > maxCopyPieces || req.Target < 0 {
		return false
	}
	if (req.Layout == audiocut.LayoutChunks) != (req.Target > 0) {
		return false
	}
	switch req.Layout {
	case audiocut.LayoutWhole, audiocut.LayoutParts, audiocut.LayoutChunks:
	default:
		return false
	}
	seen := map[string]bool{}
	for _, piece := range req.Pieces {
		if !validPieceID(piece) || seen[piece] {
			return false
		}
		seen[piece] = true
	}
	return true
}

// validPieceID accepts the contract's ids, which name a title and a piece.
func validPieceID(id string) bool { return services.ValidID(id) }

// CopyState answers how a job stands.
func (s *Service) CopyState(id string) (CopyJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.copies[id]
	if job == nil {
		return CopyJob{}, ErrCopyUnknown
	}
	return job.viewLocked(), nil
}

// RetryCopy tries a job's failed pieces again, the named ones or all of them. A piece whose
// file is still spooled is sent again without fetching it.
func (s *Service) RetryCopy(id string, pieces []string) (CopyJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.copies[id]
	if job == nil {
		return CopyJob{}, ErrCopyUnknown
	}
	for _, piece := range job.pieces {
		if piece.view.State != PieceFailed || piece.view.Error == FailCancelled || (len(pieces) > 0 && !slices.Contains(pieces, piece.view.ID)) {
			continue
		}
		select {
		case job.retries <- piece:
			piece.view.State, piece.view.Error = PieceWaiting, ""
		default:
		}
	}
	return job.viewLocked(), nil
}

// CancelCopy stops a job: no new piece is fetched and the one under way is aborted.
// Pieces already on Yoto stay ready.
func (s *Service) CancelCopy(id string) (CopyJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.copies[id]
	if job == nil {
		return CopyJob{}, ErrCopyUnknown
	}
	if job.cancel != nil {
		job.cancel()
	}
	for _, piece := range job.pieces {
		if piece.view.State != PieceReady {
			piece.view.State, piece.view.Error = PieceFailed, FailCancelled
		}
	}
	return job.viewLocked(), nil
}

// viewLocked is the page's view of a job. The caller holds Service.mu.
func (j *copyJob) viewLocked() CopyJob {
	out := CopyJob{ID: j.id, Service: j.req.Service, Item: j.req.Item, Media: j.req.Media, Pieces: make([]CopyPiece, 0, len(j.pieces))}
	for _, piece := range j.pieces {
		view := piece.view
		if view.Audio != nil {
			audio := *view.Audio
			view.Audio = &audio
		}
		out.Pieces = append(out.Pieces, view)
	}
	return out
}

// pruneCopies forgets jobs that stopped more than keepFor ago, and their spool files. The
// caller holds mu.
func (s *Service) pruneCopies(now time.Time) {
	for id, job := range s.copies {
		if !job.finished.IsZero() && now.Sub(job.finished) > keepFor {
			delete(s.copies, id)
			s.dropOriginalsLocked(job)
			s.removeSpool(id)
		}
	}
}

// setPiece changes a piece's view under mu.
func (s *Service) setPiece(piece *copyPiece, change func(*CopyPiece)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&piece.view)
	if piece.view.State == PieceReady {
		s.addSoon()
	}
}

// runCopy works through one job until every piece is ready or failed and no retry is asked
// for within keepFor, at most copyPieceSlots pieces at a time across all jobs.
func (s *Service) runCopy(ctx context.Context, job *copyJob) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	job.cancel = cancel
	s.mu.Unlock()
	var wg sync.WaitGroup
	defer wg.Wait()
	s.planPieces(ctx, job, s.opts.Prepare)
	start := func(piece *copyPiece) {
		select {
		case s.copySlots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Go(func() {
			defer func() { <-s.copySlots }()
			s.copyPiece(ctx, job, piece)
			s.noteFinished(job)
		})
	}
	for _, piece := range job.pieces {
		if s.pieceState(piece) == PieceWaiting {
			start(piece)
		}
	}
	s.noteFinished(job)
	idle := time.NewTimer(keepFor)
	defer idle.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait() // a piece still stopping may be writing to the folder
			s.forgetSpool(job)
			return
		case piece := <-job.retries:
			start(piece)
			idle.Reset(keepFor)
		case <-idle.C:
			wg.Wait()
			s.forgetCopy(job)
			return
		}
	}
}

// forgetCopy drops a job nobody has asked to retry for keepFor, and its spool files. A
// retry asked for later starts a new job.
func (s *Service) forgetCopy(job *copyJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copies[job.id] == job {
		delete(s.copies, job.id)
	}
	s.dropOriginalsLocked(job)
	s.removeSpool(job.id)
}

// forgetSpool removes a stopped job's files, keeping the job to answer how it stands.
func (s *Service) forgetSpool(job *copyJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropOriginalsLocked(job)
	s.removeSpool(job.id)
}

func (s *Service) pieceState(piece *copyPiece) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return piece.view.State
}

// noteFinished marks when a job had nothing left under way, so it is forgotten keepFor later.
func (s *Service) noteFinished(job *copyJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, piece := range job.pieces {
		if piece.view.State != PieceReady && piece.view.State != PieceFailed {
			job.finished = time.Time{}
			return
		}
	}
	job.finished = s.opts.Now()
}
