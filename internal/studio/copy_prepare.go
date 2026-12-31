package studio

import (
	"context"
	"errors"
	"slices"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/services"
)

// A service may have to get a title's files before it can pass them on, as when it downloads
// a bought book. It then answers "ask again", and asking is what keeps it at work.

// whenPrepared asks until the service has the title's files, waiting as long as it says
// between tries. waiting is called each time it is not ready. The last answer stands when
// limit has passed or ctx ends; any other failure is returned at once.
func whenPrepared[T any](ctx context.Context, limit time.Duration, waiting func(), ask func() (T, error)) (T, error) {
	late := time.NewTimer(limit)
	defer late.Stop()
	for {
		out, err := ask()
		var failure services.Failure
		if !errors.As(err, &failure) || failure.Code != services.FailPreparing {
			return out, err
		}
		waiting()
		select {
		case <-ctx.Done():
			return out, err
		case <-late.C:
			return out, err
		case <-time.After(max(failure.Wait, time.Millisecond)):
		}
	}
}

// markPreparing shows a job's waiting pieces as held up by the service.
func (s *Service) markPreparing(job *copyJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, piece := range job.pieces {
		if piece.view.State == PieceWaiting {
			piece.view.State = PiecePreparing
		}
	}
}

// fetchWait is how long a piece that holds one of the places for making pieces waits.
func (s *Service) fetchWait() time.Duration { return min(s.opts.Prepare, fetchPrepare) }

// planPieces reads the title's originals again, plans them and matches the page's pieces
// to the plan. A piece the plan no longer has failed as changed. While the service is still
// getting the title's files the pieces say so, for at most wait.
func (s *Service) planPieces(ctx context.Context, job *copyJob, wait time.Duration) {
	kept, files, err := s.originals(ctx, job, wait)
	var pieces []audiocut.Piece
	if err == nil {
		pieces, err = s.cutPlan(files, job.req.Layout, job.req.Target, job.req.Tempo)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	job.files, job.kept = files.Files, kept
	for _, piece := range job.pieces {
		if piece.view.State != PieceWaiting && piece.view.State != PiecePreparing {
			continue
		}
		piece.view.State = PieceWaiting
		if err != nil {
			piece.view.State, piece.view.Error = PieceFailed, copyFailure(err)
			continue
		}
		i := slices.IndexFunc(pieces, func(p audiocut.Piece) bool { return p.ID == piece.view.ID })
		if i < 0 {
			piece.view.State, piece.view.Error = PieceFailed, FailChanged
			if job.req.Media > 0 { // another file stands where the kept one did
				piece.view.Error = FailKeptGone
			}
			continue
		}
		piece.plan = &pieces[i]
		piece.view.Title = pieces[i].Title
		if job.req.Media > 0 {
			piece.view.Title = keptTitle(kept.Name, pieces[i], len(pieces))
		}
	}
}

// originals reads what a job's pieces are made from: the kept file of a job with Media, or
// the connected title's files, waiting for the service at most wait.
func (s *Service) originals(ctx context.Context, job *copyJob, wait time.Duration) (KeptAudio, services.Files, error) {
	if job.req.Media > 0 {
		return s.keptOriginal(ctx, job.req.Media)
	}
	files, err := whenPrepared(ctx, wait, func() { s.markPreparing(job) }, func() (services.Files, error) {
		return s.opts.Files.TitleFiles(ctx, job.req.Service, job.req.Item, "")
	})
	return KeptAudio{}, files, err
}
