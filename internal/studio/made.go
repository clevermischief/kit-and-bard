package studio

import (
	"context"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
)

// What a chapter's audio was made from, kept after its draft is gone. A draft says it
// in each chapter's own record while it lasts, but a draft goes once its card is made, and a
// parent must still be able to see that audio was cut from a longer file or made to play
// faster. So each piece is also written down under Yoto's reference for it, and a card
// opened for editing gets the record back on every chapter whose audio Studio made.

// Made says what Studio made one piece of audio from.
type Made struct {
	Audio  string // Yoto's reference for the piece as it was sent
	Source string // the kept file's own hash
	// Media is the file in Studio files while it is still kept there, else 0. The store
	// answers it; it is not written.
	Media      int64
	Name       string  // what the file was called
	Start, End float64 // the stretch of the file, in seconds
	Tempo      int     // hundredths of the recorded speed; 100 as recorded
	MadeAt     time.Time
}

// MadeStore keeps what audio was made from.
type MadeStore interface {
	SaveMade(ctx context.Context, m Made) error
	// MadeByAudio is what the audio with this reference was made from, if Studio made it.
	MadeByAudio(ctx context.Context, sha256 string) (Made, bool, error)
}

// madePieceID stands in for a piece's id on a record read back from the store: the plan
// that named the piece is long gone, and nothing follows such a record.
const madePieceID = "made"

// keepMade writes down what a piece of a kept file was made from. A failure is logged and
// the piece still goes onto the card: its draft says the same while it lasts.
func (s *Service) keepMade(ctx context.Context, job *copyJob, made madePiece, audio builder.AudioRef) {
	m := Made{Audio: audio.SHA256, Source: job.kept.SHA256, Name: job.kept.Name, Start: made.start, End: max(made.start, made.end),
		Tempo: max(job.req.Tempo, 100), MadeAt: s.opts.Now()}
	if err := s.opts.Store.SaveMade(ctx, m); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: keep what a piece was made from", "err", err)
	}
}

// markMade puts back, on each chapter of a card opened for editing, what Studio made its
// audio from. A chapter of several tracks keeps its tracks as Yoto has them and is not
// marked. A record that cannot be read is logged: the card is still edited.
func (s *Service) markMade(ctx context.Context, d *builder.Draft) {
	for i := range d.Items {
		it := &d.Items[i]
		if it.Audio == nil || it.Copy != nil {
			continue
		}
		m, ok, err := s.opts.Store.MadeByAudio(ctx, it.Audio.SHA256)
		if err != nil {
			s.opts.Logger.WarnContext(ctx, "studio: read what a chapter was made from", "err", err)
			return
		}
		if ok {
			it.Copy = madeCopy(m, it.Audio.Duration)
		}
	}
}

// madeCopy is the record a chapter carries: as a draft writes it for a piece of a kept file,
// with no job to follow. A speed as recorded is left out, as there.
func madeCopy(m Made, seconds float64) *builder.Copy {
	c := &builder.Copy{Piece: madePieceID, Layout: audiocut.LayoutParts, Seconds: seconds, Media: m.Media, Name: m.Name, From: m.Start, To: m.End}
	if m.Tempo > 100 {
		c.Tempo = m.Tempo
	}
	return c
}
