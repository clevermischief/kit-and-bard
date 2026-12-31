package library

import "context"

// ContentTitle is descriptive only; ordinals never authorize playback.
type ContentTitle struct {
	CardID  string `json:"card_id"`
	Chapter int64  `json:"chapter"`
	Track   int64  `json:"track"`
	Title   string `json:"title"`
}
type ContentIndex struct {
	Titles       []ContentTitle `json:"titles"`
	IndexedCards int64          `json:"indexed_cards"`
	TotalCards   int64          `json:"total_cards"`
	Truncated    bool           `json:"truncated"`
}

func (s *Service) Contents(ctx context.Context) (ContentIndex, error) {
	version := s.opts.AccountVersion()
	snapshot, err := s.Current(ctx)
	if err != nil {
		return ContentIndex{}, err
	}
	result := ContentIndex{Titles: []ContentTitle{}, TotalCards: int64(len(snapshot.Cards))}
	if s.opts.LoadContents == nil || len(snapshot.Cards) == 0 {
		return result, nil
	}
	result, err = s.opts.LoadContents(ctx, -(s.opts.Now().Unix()/86400 + 1))
	if version != s.opts.AccountVersion() || s.version.Load() != version {
		return ContentIndex{}, ErrAccountChanged
	}
	if err != nil {
		return ContentIndex{}, err
	}
	// Intersect again to exclude cards removed during a concurrent library sync.
	snapshot, err = s.Current(ctx)
	if err != nil {
		return ContentIndex{}, err
	}
	members := make(map[string]bool, len(snapshot.Cards))
	for _, card := range snapshot.Cards {
		members[card.ID] = true
	}
	titles := make([]ContentTitle, 0, len(result.Titles))
	for _, title := range result.Titles {
		if members[title.CardID] {
			titles = append(titles, title)
		}
	}
	result.Titles, result.TotalCards = titles, int64(len(snapshot.Cards))
	result.IndexedCards = min(result.IndexedCards, result.TotalCards)
	return result, nil
}
