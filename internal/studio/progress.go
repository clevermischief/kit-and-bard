package studio

import (
	"slices"

	"kitandbard/internal/builder"
)

// Progress is how a draft's audio stands.
type Progress struct {
	Waiting int // files sent to Yoto or being copied, with no reference yet
	Failed  int // files Yoto or the service gave up on: the parent has to look
}

// Standing answers a draft as it will be once the files that have finished here are written
// into it, and how the rest of its audio stands, from the uploads and copy jobs this server
// follows. It changes nothing.
//
// An upload the server no longer knows, after a restart, counts as on its way: opening the
// draft asks Yoto again. A copy job it no longer knows was interrupted, so its pieces count
// as failed, as the page shows them.
func (s *Service) Standing(d builder.Draft) (builder.Draft, Progress) {
	settled, _, p := s.settle(d)
	return settled, p
}

// settle answers d with every finished upload and copied piece in place, as the open page
// writes them, whether that changed anything, and how the rest stand. d is left as it was.
func (s *Service) settle(d builder.Draft) (builder.Draft, bool, Progress) {
	var p Progress
	changed := false
	d.Items = slices.Clone(d.Items)
	s.mu.Lock()
	defer s.mu.Unlock()
	one := func(audio **builder.AudioRef, upload *string, cp *builder.Copy) {
		if *audio != nil || (*upload == "" && cp == nil) {
			return
		}
		ref, failed := s.standingLocked(*upload, cp)
		switch {
		case ref != nil:
			*audio, *upload, changed = ref, "", true
		case failed:
			p.Failed++
		default:
			p.Waiting++
		}
	}
	for i := range d.Items {
		it := &d.Items[i]
		one(&it.Audio, &it.Upload, it.Copy)
		it.Tracks = slices.Clone(it.Tracks)
		for j := range it.Tracks {
			t := &it.Tracks[j]
			one(&t.Audio, &t.Upload, t.Copy)
		}
	}
	return d, changed, p
}

// standingLocked answers how one file on its way stands: its reference once Yoto has it, or
// whether it failed. An upload wins over a copy, as on the page. The caller holds mu.
func (s *Service) standingLocked(upload string, cp *builder.Copy) (*builder.AudioRef, bool) {
	if upload != "" {
		e := s.uploads[upload]
		if e == nil {
			return nil, false
		}
		if e.upload.State == UploadReady && e.upload.Audio != nil {
			ref := *e.upload.Audio
			return &ref, false
		}
		return nil, e.upload.State == UploadFailed
	}
	job := s.copies[cp.Job]
	if job == nil {
		return nil, true
	}
	for _, piece := range job.pieces {
		if piece.view.ID != cp.Piece {
			continue
		}
		if piece.view.State == PieceReady && piece.view.Audio != nil {
			ref := *piece.view.Audio
			return &ref, false
		}
		return nil, piece.view.State == PieceFailed
	}
	return nil, true
}

// forgotten lists the uploads d still waits for that the server no longer follows.
func (s *Service) forgotten(d builder.Draft) []uploadJob {
	var out []uploadJob
	s.mu.Lock()
	defer s.mu.Unlock()
	one := func(audio *builder.AudioRef, upload, title string, own *bool) {
		if audio != nil || upload == "" || s.uploads[upload] != nil {
			return
		}
		loudnorm := d.Loudnorm
		if own != nil {
			loudnorm = *own
		}
		out = append(out, uploadJob{id: upload, title: trackTitle(title), loudnorm: loudnorm})
	}
	for _, it := range d.Items {
		one(it.Audio, it.Upload, it.Title, it.Loudnorm)
		for _, t := range it.Tracks {
			one(t.Audio, t.Upload, t.Title, t.Loudnorm)
		}
	}
	return out
}
