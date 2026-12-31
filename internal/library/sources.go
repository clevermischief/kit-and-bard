package library

import (
	"context"
	"errors"

	"kitandbard/internal/yoto"
)

// ErrSourceUnavailable means the card body could not be read (for example a
// missing account permission), so its stream and icon addresses are unknown.
var ErrSourceUnavailable = errors.New("card source unavailable")

// Sources returns the stream and web-icon addresses of a current household
// card from its saved body, reading the card once if none is saved.
func (s *Service) Sources(ctx context.Context, id string) (yoto.CardSources, error) {
	card, err := s.libraryMember(ctx, id)
	if err != nil {
		return nil, err
	}
	detail, err := s.loadOrFetchDetail(ctx, card)
	if errors.Is(err, yoto.ErrScopeMissing) {
		return nil, ErrSourceUnavailable
	}
	if err != nil {
		return nil, err
	}
	s.noteStreams(id, detail)
	if len(detail.Source) == 0 {
		return nil, ErrSourceUnavailable
	}
	return yoto.ParseCardSources(detail.Source)
}

// StreamRef names one stream track of a household card.
type StreamRef struct {
	Card, Chapter, Track string
}

func (s *Service) noteStreams(card string, detail yoto.CardDetail) {
	var refs []StreamRef
	for _, chapter := range detail.Chapters {
		for _, track := range chapter.Tracks {
			if track.Type == "stream" && chapter.Key != "" && track.Key != "" {
				refs = append(refs, StreamRef{Card: card, Chapter: chapter.Key, Track: track.Key})
			}
		}
	}
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	if len(refs) == 0 {
		delete(s.streams, card)
	} else {
		s.streams[card] = refs
	}
}

// StreamTracks lists the stream tracks of current household cards, as far as the library
// warmer has read them. It reads nothing from the provider.
func (s *Service) StreamTracks(ctx context.Context) ([]StreamRef, error) {
	snapshot, err := s.Current(ctx)
	if err != nil {
		return nil, err
	}
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	var refs []StreamRef
	for _, card := range snapshot.Cards {
		refs = append(refs, s.streams[card.ID]...)
	}
	return refs, nil
}
