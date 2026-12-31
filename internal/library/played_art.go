package library

import (
	"context"

	"kitandbard/internal/yoto"
)

// PlayedItem names one listened item, by card and the chapter and track keys the player reported.
type PlayedItem struct{ Card, Chapter, Track string }

// PlayedArt is what Activity shows beside a listened item: the card's cover, the
// item's icon and the label the player draws. Any of them may be missing.
type PlayedArt struct {
	CoverURL string
	IconURL  string
	// WebIcon means the item names a web-address icon, fetched through the dashboard.
	WebIcon bool
	Label   string
}

// PlayedArt looks items up in what is already kept: the library listing for covers and
// the saved card details for icons and labels. It never reads Yoto, so a card whose
// details were not read yet simply has no icon or label.
func (s *Service) PlayedArt(ctx context.Context, items []PlayedItem) []PlayedArt {
	result := make([]PlayedArt, len(items))
	snapshot, err := s.Current(ctx)
	if err != nil {
		return result
	}
	members := make(map[string]yoto.LibraryCard, len(snapshot.Cards))
	for _, card := range s.PresentCards(snapshot.Cards) {
		members[card.ID] = card
	}
	details := make(map[string]*yoto.CardDetail)
	for index, item := range items {
		card, found := members[item.Card]
		if !found || ctx.Err() != nil {
			continue
		}
		result[index].CoverURL = card.CoverURL
		detail, read := details[item.Card]
		if !read {
			detail = s.savedDetail(ctx, card)
			details[item.Card] = detail
		}
		if detail != nil {
			result[index].IconURL, result[index].WebIcon, result[index].Label = playedItem(*detail, item.Chapter, item.Track)
		}
	}
	return result
}

// savedDetail is the card's saved details for its current version, or nil.
func (s *Service) savedDetail(ctx context.Context, card yoto.LibraryCard) *yoto.CardDetail {
	if s.opts.LoadDetail == nil {
		return nil
	}
	version := -(s.opts.Now().Unix()/86400 + 1)
	if card.ChangedAt != nil {
		version = *card.ChangedAt
	}
	detail, found, err := s.opts.LoadDetail(ctx, card.ID, version)
	if err != nil || !found {
		return nil
	}
	return &detail
}

// playedItem finds the chapter and track: the track's icon and label, else its chapter's.
func playedItem(detail yoto.CardDetail, chapterKey, trackKey string) (icon string, web bool, label string) {
	for _, chapter := range detail.Chapters {
		if chapterKey == "" || chapter.Key != chapterKey {
			continue
		}
		icon, web, label = chapter.IconURL, chapter.WebIcon, chapter.Label
		for _, track := range chapter.Tracks {
			if trackKey == "" || track.Key != trackKey {
				continue
			}
			if track.IconURL != "" || track.WebIcon {
				icon, web = track.IconURL, track.WebIcon
			}
			label = yoto.PlayedLabel(chapter, track)
		}
		return icon, web, label
	}
	return "", false, ""
}
