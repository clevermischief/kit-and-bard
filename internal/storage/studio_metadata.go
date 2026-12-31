package storage

import (
	"context"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

// StudioMetadata uses only the shared-library schema, including in combined
// mode. Its return type cannot carry listening dates or player capabilities.
func (s *Store) StudioMetadata(ctx context.Context) ([]library.MetadataCard, error) {
	snapshot, err := s.loadSharedLibrary(ctx)
	if err != nil {
		return nil, err
	}
	cards := make([]library.MetadataCard, 0, len(snapshot.Cards))
	for _, card := range snapshot.Cards {
		cards = append(cards, library.MetadataFromDetail(yoto.CardDetail{Card: card}).Card)
	}
	return cards, nil
}
