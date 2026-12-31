package studio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
	"kitandbard/internal/services"
	"kitandbard/internal/yoto"
)

// copyPiece takes one piece from the service's originals to a Yoto reference: reuse one
// copied before with the same tag, else make it from the spooled originals, send it to an
// upload slot and follow its transcode. The originals stay until no unfinished piece needs
// them, so Try again makes the piece again without fetching.
func (s *Service) copyPiece(ctx context.Context, job *copyJob, piece *copyPiece) {
	plan, ok := s.planOf(piece)
	if !ok {
		s.planPieces(ctx, job, s.fetchWait()) // a retry of a piece whose plan could not be read
		if plan, ok = s.planOf(piece); !ok {
			return
		}
	}
	if s.reuseCopied(ctx, job, piece, plan) {
		s.dropOriginals(job)
		return
	}
	s.setPiece(piece, func(v *CopyPiece) { v.State, v.Error = PieceCopying, "" })
	made, failure := s.makePiece(ctx, job, plan)
	if failure == "" {
		var upload string
		upload, failure = s.sendPiece(ctx, made.path)
		if made.temp {
			_ = os.Remove(made.path)
		}
		if failure == "" {
			s.setPiece(piece, func(v *CopyPiece) { v.State = PieceTranscoding })
			made.upload = upload
			failure = s.transcode(ctx, job, piece, plan, made)
		}
	}
	if failure != "" {
		s.failPiece(ctx, piece, failure)
		return
	}
	s.dropOriginals(job)
}

// transcode follows the upload with the shared follow-up and keeps where it came from.
func (s *Service) transcode(ctx context.Context, job *copyJob, piece *copyPiece, plan audiocut.Piece, made madePiece) string {
	if err := s.follow(uploadJob{id: made.upload, title: s.pieceTitle(piece, plan), loudnorm: job.req.Loudnorm}); err != nil {
		return FailTranscodeLost
	}
	done, ok := s.awaitUpload(ctx, made.upload)
	switch {
	case !ok:
		return FailCancelled
	case done.State != UploadReady || done.Audio == nil:
		return done.Error
	}
	s.keepCopied(ctx, job, plan, made, *done.Audio)
	s.setPiece(piece, func(v *CopyPiece) {
		v.State, v.Audio, v.From, v.To = PieceReady, done.Audio, made.start, max(made.start, made.end)
	})
	return ""
}

// pieceTitle is what a piece's audio is called in the reuse list: the title's own name for
// it, or a kept file's name and the piece's number.
func (s *Service) pieceTitle(piece *copyPiece, plan audiocut.Piece) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if piece.view.Title != "" {
		return trackTitle(piece.view.Title)
	}
	return trackTitle(plan.Title)
}

// madePiece is a piece on disk and where it really starts and ends on the title's timeline:
// a cut inside a chapter may have moved to a pause. temp says the file is the piece's own.
type madePiece struct {
	path       string
	temp       bool
	start, end float64
	upload     string // Yoto's upload id, once sent
}

// makePiece makes a piece from its originals: an MP3 original that fits as it is, or the
// stretch FFmpeg cuts, joins and converts to MP3, a cut inside a chapter moved to the pause
// nearest it. Both pieces either side of a cut find the same pause.
func (s *Service) makePiece(ctx context.Context, job *copyJob, plan audiocut.Piece) (madePiece, string) {
	inputs := make([]audiocut.Input, 0, len(plan.Segments))
	for _, seg := range plan.Segments {
		path, failure := s.originalPath(ctx, job, seg.File)
		if failure != "" {
			return madePiece{}, failure
		}
		inputs = append(inputs, audiocut.Input{Path: path, From: seg.From, To: seg.To})
	}
	made := madePiece{path: inputs[0].Path, start: plan.Start, end: plan.Start + plan.Seconds}
	if plan.Whole {
		return made, ""
	}
	if s.opts.FFmpeg == nil {
		return madePiece{}, FailNeedsCut
	}
	first, last := &inputs[0], &inputs[len(inputs)-1]
	if plan.QuietFrom {
		at, _ := s.opts.FFmpeg.QuietNear(ctx, first.Path, first.From, quietWindow)
		made.start += at - first.From
		first.From = at
	}
	if plan.QuietTo {
		at, _ := s.opts.FFmpeg.QuietNear(ctx, last.Path, last.To, quietWindow)
		made.end += at - last.To
		last.To = at
	}
	made.path, made.temp = s.spoolPath(job.id, plan.ID+".mp3"), true
	// A kept file's job has fetched nothing, so its folder may not be there yet.
	if err := os.MkdirAll(filepath.Dir(made.path), 0o700); err != nil {
		return madePiece{}, FailSpool
	}
	if err := s.opts.FFmpeg.MakeMP3(ctx, inputs, made.path, audiocut.Encoding{Bitrate: audiocut.Bitrate, Tempo: tempoOf(job.req.Tempo)}); err != nil {
		_ = os.Remove(made.path)
		if ctx.Err() != nil {
			return madePiece{}, FailCancelled
		}
		return madePiece{}, FailConvert
	}
	if size := fileSize(made.path); size <= 0 || size > s.limits.UploadBytes {
		_ = os.Remove(made.path)
		return madePiece{}, FailTooLarge
	}
	return made, ""
}

// planOf is the plan of a piece, once the originals have been read.
func (s *Service) planOf(piece *copyPiece) (audiocut.Piece, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if piece.plan == nil {
		return audiocut.Piece{}, false
	}
	return *piece.plan, true
}

// reuseCopied finishes a piece from one copied before with the same tag and loudness:
// nothing is fetched or uploaded.
func (s *Service) reuseCopied(ctx context.Context, job *copyJob, piece *copyPiece, plan audiocut.Piece) bool {
	if job.req.Media > 0 {
		return false // a kept file's pieces are not recorded
	}
	found, ok, err := s.opts.Store.CopiedPiece(ctx, CopyKey{Service: job.req.Service, Item: job.req.Item, Piece: plan.ID, ETag: plan.ETag, Loudnorm: job.req.Loudnorm})
	if err != nil || !ok {
		return false
	}
	audio := found.Audio
	s.setPiece(piece, func(v *CopyPiece) { v.State, v.Audio, v.Error = PieceReady, &audio, "" })
	return true
}

// sendPiece asks Yoto for an upload slot and PUTs the piece to it as MP3 with its length. It
// answers the upload's id, or a failure code.
func (s *Service) sendPiece(ctx context.Context, path string) (string, string) {
	file, err := os.Open(path)
	if err != nil {
		return "", FailSpool
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "", FailSpool
	}
	slot, err := s.opts.Yoto.UploadSlot(ctx)
	if err != nil {
		return "", uploadFailure(err)
	}
	if err := s.opts.Putter.PutAudio(ctx, slot, yoto.AudioFile{Body: file, Size: info.Size(), ContentType: audiocut.MP3}); err != nil {
		return "", uploadFailure(err)
	}
	return slot.ID, ""
}

func uploadFailure(err error) string {
	if errors.Is(err, yoto.ErrSignInRequired) {
		return FailSignIn
	}
	return FailUpload
}

// awaitUpload waits for the shared transcode follow-up to finish an upload. false means
// the job was stopped first.
func (s *Service) awaitUpload(ctx context.Context, id string) (Upload, bool) {
	for {
		if upload, ok := s.UploadState(id); ok && upload.State != UploadTranscoding {
			return upload, true
		}
		select {
		case <-ctx.Done():
			return Upload{}, false
		case <-time.After(s.opts.Poll):
		}
	}
}

// keepCopied records where a piece came from, beside its reference. Failing to keep it
// only loses reuse and listening reports: the draft still gets the reference.
func (s *Service) keepCopied(ctx context.Context, job *copyJob, plan audiocut.Piece, made madePiece, audio builder.AudioRef) {
	if job.req.Media > 0 {
		s.keepMade(ctx, job, made, audio)
		return
	}
	copied := Copied{Service: job.req.Service, Item: job.req.Item, Piece: plan.ID, ETag: plan.ETag, Title: trackTitle(plan.Title),
		Parts: slices.Clone(plan.Parts), Start: made.start, End: max(made.start, made.end), Audio: audio, CopiedAt: s.opts.Now()}
	if err := s.opts.Store.SaveCopied(ctx, copied); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: keep where a copied piece came from", "err", err)
	}
}

// failPiece marks a piece failed, as cancelled when its job was stopped.
func (s *Service) failPiece(ctx context.Context, piece *copyPiece, failure string) {
	if ctx.Err() != nil {
		failure = FailCancelled
	}
	if failure == "" {
		failure = FailTranscodeLost
	}
	s.setPiece(piece, func(v *CopyPiece) { v.State, v.Error = PieceFailed, failure })
}

// copyFailure is a piece's failure code for an error from the service or the plan.
func copyFailure(err error) string {
	if code, ok := keptFailure(err); ok {
		return code
	}
	var failure services.Failure
	switch {
	case errors.As(err, &failure):
		return "service_" + failure.Code
	case errors.Is(err, ErrNeedsFFmpeg):
		return FailNeedsCut
	case errors.Is(err, services.ErrNotFound):
		return "service_connection_not_found"
	}
	return "service_unavailable"
}
