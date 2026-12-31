package studio

import (
	"context"
	"errors"
	"strings"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

const (
	indexEvery    = 6 * time.Hour // how stale the reuse index may get before a read starts again
	maxIndexBody  = 2097152       // the Studio store's limit on a card body
	indexAttempts = time.Minute   // a failed index waits this long before it is tried again
)

// Indexing says whether the household's own cards are being read, and when that last
// finished.
type Indexing struct {
	Running  bool
	Finished time.Time // zero before the first read
}

// IndexState reports the reuse index's state.
func (s *Service) IndexState() Indexing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Indexing{Running: s.indexing, Finished: s.indexedAt}
}

// RefreshIndex asks Run to read the household's own cards again, unless that happened
// recently or is happening now. force skips the age check.
func (s *Service) RefreshIndex(force bool) {
	now := s.opts.Now()
	s.mu.Lock()
	due := !s.indexing && (force || now.Sub(s.indexedAt) > indexEvery) && now.Sub(s.indexTried) > indexAttempts
	if due {
		s.indexTried, s.indexing = now, true
	}
	s.mu.Unlock()
	if !due {
		return
	}
	select {
	case s.indexJobs <- struct{}{}:
	default:
	}
}

// index reads the household's own MYO cards with the Studio grant and adds their
// uploaded tracks to the reuse store. Cards unchanged since the last read are
// skipped. Cards shared with the household are not listed, so their audio is left out.
func (s *Service) index(ctx context.Context) {
	err := s.readOwnCards(ctx)
	if !errors.Is(err, yoto.ErrSignInRequired) && ctx.Err() == nil {
		s.indexIcons(ctx)
	}
	s.mu.Lock()
	s.indexing = false
	if err == nil {
		s.indexedAt = s.opts.Now()
	}
	s.mu.Unlock()
	switch {
	case errors.Is(err, yoto.ErrSignInRequired):
		s.opts.Logger.DebugContext(ctx, "studio: own cards not read; Studio is not signed in")
	case err != nil && ctx.Err() == nil:
		s.opts.Logger.WarnContext(ctx, "studio: read own cards", "err", err)
	}
}

func (s *Service) readOwnCards(ctx context.Context) error {
	known, err := s.opts.Store.CardVersions(ctx)
	if err != nil {
		return err
	}
	cards, err := s.opts.Yoto.OwnCards(ctx)
	if err != nil {
		return err
	}
	listed := make(map[string]bool, len(cards))
	for _, card := range cards {
		listed[card.ID] = true
		if seen, ok := known[card.ID]; ok && !card.UpdatedAt.IsZero() && seen.UnixMilli() == card.UpdatedAt.UnixMilli() {
			continue
		}
		if err := s.indexCard(ctx, card); err != nil {
			if errors.Is(err, yoto.ErrSignInRequired) || ctx.Err() != nil {
				return err
			}
			// One unreadable card does not stop the rest. It is not recorded, so the next
			// read tries it again.
			s.opts.Logger.WarnContext(ctx, "studio: read own card", "err", err)
		}
	}
	return s.forgetDeleted(ctx, known, listed)
}

// forgetDeleted removes the cards deleted in the Yoto app since the last read.
func (s *Service) forgetDeleted(ctx context.Context, known map[string]time.Time, listed map[string]bool) error {
	for id := range known {
		if listed[id] {
			continue
		}
		if err := s.opts.Store.ForgetCard(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) indexCard(ctx context.Context, card yoto.OwnCard) error {
	s.publish.Lock()
	defer s.publish.Unlock()
	body, err := s.opts.Yoto.OwnCardContent(ctx, card.ID)
	if err != nil {
		return err
	}
	return s.indexBody(ctx, card, body)
}

// Both the account index and a verified write update the same current-card projection.
func (s *Service) indexBody(ctx context.Context, card yoto.OwnCard, body yoto.OwnCardBody) error {
	if body.CoverURL != "" {
		card.CoverURL = body.CoverURL
	}
	if !body.UpdatedAt.IsZero() {
		card.UpdatedAt = body.UpdatedAt
	}
	indexed := IndexedCard{ID: card.ID, Title: trackTitle(body.Title), CoverURL: card.CoverURL, UpdatedAt: card.UpdatedAt,
		Editable: !body.Podcast, Body: body.Source}
	if len(indexed.Body) > maxIndexBody {
		indexed.Body, indexed.Editable = nil, false // too big to keep, so too big to edit safely
	}
	for _, t := range body.Tracks {
		track := LibraryTrack{Chapter: t.Chapter, ChapterKey: t.ChapterKey, ChapterTitle: trackTitle(t.ChapterTitle), Label: t.Label,
			TrackKey: t.TrackKey, Title: trackTitle(t.Title), Icon: t.Icon, IconURL: t.IconURL}
		if ref, ok := reusableTrack(t); ok {
			track.Audio = &ref
		} else if t.Type == "stream" && validStream(t.TrackURL) {
			track.StreamURL = t.TrackURL
		}
		indexed.Tracks = append(indexed.Tracks, track)
	}
	return s.opts.Store.SaveIndexedCard(ctx, s.opts.Now(), indexed)
}

func validStream(raw string) bool {
	probe := builder.Draft{Title: "x", Items: []builder.Item{{Title: "x", Stream: &builder.Stream{URL: raw}}}}
	return len(builder.Validate(probe, builder.DefaultLimits())) == 0
}

// reusableTrack turns an uploaded track into a reference the builder can use again. A
// stream, or a track without the transcoded format, is skipped: the format is never
// guessed.
func reusableTrack(t yoto.OwnTrack) (builder.AudioRef, bool) {
	sha, ok := strings.CutPrefix(t.TrackURL, "yoto:#")
	ref := builder.AudioRef{SHA256: sha, Format: t.Format, Channels: t.Channels, Duration: t.Duration, FileSize: t.FileSize}
	if ref.Channels != "mono" && ref.Channels != "stereo" {
		ref.Channels = ""
	}
	if !ok || t.Type == "stream" || ref.Duration < 0 || ref.FileSize < 0 {
		return builder.AudioRef{}, false
	}
	probe := builder.Draft{Title: "x", Items: []builder.Item{{Title: "x", Audio: &ref}}}
	for _, p := range builder.Validate(probe, builder.Limits{TrackSeconds: ref.Duration + 1}) {
		if p.Code == builder.CodeAudioRefInvalid || p.Code == builder.CodeAudioFormatMissing {
			return builder.AudioRef{}, false
		}
	}
	return ref, true
}
