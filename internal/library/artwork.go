package library

import (
	"context"
	"strconv"
	"time"

	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

type Artwork interface {
	URL(string, string) string
	CoverURL(string, string) string // a cover's tile, the copy the dashboard shows
	Warm(context.Context, string) error
	Prune(context.Context) error
}

type WarmStatus struct {
	Indexing    bool `json:"indexing"`
	CardsDone   int  `json:"cards_done"`
	CardsTotal  int  `json:"cards_total"`
	CardsFailed int  `json:"cards_failed"`
}

func (s *Service) WarmStatus() WarmStatus {
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	return s.progress
}
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run owns the single metadata/cache warmer. Cancellation joins all of its
// bounded reads; no account token, audio request or detached job is retained.
func (s *Service) Run(ctx context.Context) {
	if s.opts.Artwork == nil || s.opts.Ready == nil {
		return
	}
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	s.Wake()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-timer.C:
		}
		if !s.opts.Ready(ctx) {
			continue
		}
		s.warmLibrary(reqid.Job(ctx, "library"))
	}
}

func (s *Service) warmLibrary(ctx context.Context) {
	snapshot, err := s.Current(ctx)
	if err != nil {
		return
	}
	if snapshot.SyncedAt == 0 || s.opts.Now().Sub(time.UnixMilli(snapshot.SyncedAt)) >= time.Hour {
		syncCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
		snapshot, err = s.Sync(syncCtx)
		cancel()
		if err != nil {
			return
		}
	}
	s.detailMu.Lock()
	s.progress = WarmStatus{Indexing: true, CardsTotal: len(snapshot.Cards)}
	s.detailMu.Unlock()
	defer func() { s.detailMu.Lock(); s.progress.Indexing = false; s.detailMu.Unlock() }()
	s.PresentCards(snapshot.Cards) // Register the full cover queue before downloading.
	s.warmCovers(ctx, snapshot.Cards)
	for _, card := range snapshot.Cards {
		if ctx.Err() != nil || !s.opts.Ready(ctx) {
			return
		}
		work, cancel := context.WithTimeout(ctx, 50*time.Second)
		detail, err := s.loadOrFetchDetail(work, card)
		cancel()
		if err == nil {
			s.noteStreams(card.ID, detail)
			detail.Card.CoverURL, detail.Card.ChangedAt = card.CoverURL, card.ChangedAt
			s.warmDetail(ctx, detail)
		}
		s.detailMu.Lock()
		s.progress.CardsDone++
		if err != nil {
			s.progress.CardsFailed++
		}
		s.detailMu.Unlock()
	}
	_ = s.opts.Artwork.Prune(ctx)
}

func (s *Service) warmCovers(ctx context.Context, cards []yoto.LibraryCard) {
	for _, card := range cards {
		if ctx.Err() != nil {
			return
		}
		s.warmCover(ctx, card.CoverURL, artworkVersion(card, s.opts.Now()))
	}
}

func artworkVersion(card yoto.LibraryCard, now time.Time) string {
	if card.ChangedAt != nil {
		return strconv.FormatInt(*card.ChangedAt, 10)
	}
	return "unversioned-" + now.UTC().Format("2006-01-02")
}

func (s *Service) warmImage(ctx context.Context, raw, version string) {
	if s.opts.Artwork != nil && raw != "" {
		s.warmLocal(ctx, s.opts.Artwork.URL(raw, version))
	}
}

// warmCover makes the cover's tile ahead of the browser, fetching its original first.
func (s *Service) warmCover(ctx context.Context, raw, version string) {
	if s.opts.Artwork != nil && raw != "" {
		s.warmLocal(ctx, s.opts.Artwork.CoverURL(raw, version))
	}
}

func (s *Service) warmLocal(ctx context.Context, local string) {
	if local == "" {
		return
	}
	work, cancel := context.WithTimeout(ctx, 50*time.Second)
	_ = s.opts.Artwork.Warm(work, local)
	cancel()
}

// PresentCards rewrites display URLs only, leaving persisted upstream metadata
// and selection revisions unchanged. Covers point at their tiles. Registration
// performs no I/O.
func (s *Service) PresentCards(cards []yoto.LibraryCard) []yoto.LibraryCard {
	result := append([]yoto.LibraryCard{}, cards...)
	if s.opts.Artwork == nil {
		return result
	}
	for index := range result {
		result[index].CoverURL = s.opts.Artwork.CoverURL(result[index].CoverURL, artworkVersion(result[index], s.opts.Now()))
	}
	return result
}

func (s *Service) PresentDetail(detail yoto.CardDetail) yoto.CardDetail {
	if s.opts.Artwork == nil {
		return detail
	}
	detail.Card.CoverURL = s.opts.Artwork.CoverURL(detail.Card.CoverURL, artworkVersion(detail.Card, s.opts.Now()))
	for ci := range detail.Chapters {
		chapter := &detail.Chapters[ci]
		chapter.IconURL = s.opts.Artwork.URL(chapter.IconURL, "")
		for ti := range chapter.Tracks {
			chapter.Tracks[ti].IconURL = s.opts.Artwork.URL(chapter.Tracks[ti].IconURL, "")
		}
	}
	return detail
}

func (s *Service) warmDetail(ctx context.Context, detail yoto.CardDetail) {
	s.warmCover(ctx, detail.Card.CoverURL, artworkVersion(detail.Card, s.opts.Now()))
	for _, chapter := range detail.Chapters {
		s.warmImage(ctx, chapter.IconURL, "")
		for _, track := range chapter.Tracks {
			s.warmImage(ctx, track.IconURL, "")
		}
	}
}
