package library

import (
	"context"
	"errors"
	"kitandbard/internal/yoto"
)

type CardRevision struct {
	CardID   string `json:"card_id"`
	Revision int64  `json:"revision"`
}
type VisibilityChange struct {
	Visibility string         `json:"visibility"`
	Cards      []CardRevision `json:"cards"`
}

func ValidVisibilityChange(change VisibilityChange) bool {
	if !ValidVisibility(change.Visibility) || len(change.Cards) == 0 || len(change.Cards) > 500 {
		return false
	}
	seen := make(map[string]bool, len(change.Cards))
	for _, card := range change.Cards {
		if !yoto.ValidCardID(card.CardID) || card.Revision < 0 || card.Revision >= 9007199254740991 || seen[card.CardID] {
			return false
		}
		seen[card.CardID] = true
	}
	return true
}
func (s *Service) SaveVisibility(ctx context.Context, change VisibilityChange) (Annotations, error) {
	if !ValidVisibilityChange(change) {
		return Annotations{}, ErrAnnotationInvalid
	}
	snapshot, err := s.Current(ctx)
	if err != nil {
		return Annotations{}, err
	}
	members := make(map[string]bool, len(snapshot.Cards))
	for _, card := range snapshot.Cards {
		members[card.ID] = true
	}
	for _, card := range change.Cards {
		if !members[card.CardID] {
			return Annotations{}, ErrCardMissing
		}
	}
	if s.opts.Annotations == nil {
		return Annotations{}, errors.New("annotations unavailable")
	}
	return s.opts.Annotations.SaveVisibility(ctx, change)
}
