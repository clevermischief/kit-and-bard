package library

import (
	"context"
	"errors"

	"kitandbard/internal/yoto"
)

func (s *Service) loadOrFetchDetail(ctx context.Context, card yoto.LibraryCard) (yoto.CardDetail, error) {
	version := -(s.opts.Now().Unix()/86400 + 1)
	if card.ChangedAt != nil {
		version = *card.ChangedAt
	}
	if s.opts.LoadDetail != nil {
		detail, found, err := s.opts.LoadDetail(ctx, card.ID, version)
		if err != nil {
			return yoto.CardDetail{}, err
		}
		if found {
			return detail, nil
		}
	}
	if s.opts.FetchDetail == nil {
		return yoto.CardDetail{}, errors.New("card inspection unavailable")
	}
	detail, err := s.opts.FetchDetail(ctx, card.ID)
	if errors.Is(err, yoto.ErrScopeMissing) {
		detail, err = yoto.CardDetail{Card: card, Chapters: []yoto.CardChapter{}, Metadata: []yoto.CardAttribute{}}, nil
	}
	if err != nil {
		return yoto.CardDetail{}, err
	}
	if s.opts.SaveDetail != nil {
		if err := s.opts.SaveDetail(ctx, card.ID, version, detail); err != nil {
			return yoto.CardDetail{}, err
		}
	}
	return detail, nil
}
