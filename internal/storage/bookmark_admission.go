package storage

import (
	"context"
	"encoding/json"

	"kitandbard/internal/bookmarks"
)

func (p *PlayerCards) withBookmarkCard(ctx context.Context, id string, apply func(context.Context) error) error {
	return p.library.WithLibraryCards(ctx, []string{id}, func(ctx context.Context, cards []LibraryCardAccess) error {
		for _, card := range cards {
			if card.ID == id {
				return apply(ctx)
			}
		}
		return bookmarks.ErrUnavailable
	})
}

func (p *PlayerCards) Bookmark(ctx context.Context, id string) (bookmarks.View, error) {
	var result bookmarks.View
	err := p.withBookmarkCard(ctx, id, func(ctx context.Context) error {
		var err error
		result, err = p.readBookmark(ctx, id)
		return err
	})
	if err != nil {
		return bookmarks.View{}, err
	}
	return result, nil
}

func (p *PlayerCards) SetBookmark(ctx context.Context, change bookmarks.Change) (bookmarks.View, error) {
	if change.Revision < 0 || change.Revision >= 9007199254740991 || change.Now <= 0 {
		return bookmarks.View{}, bookmarks.ErrChanged
	}
	var result bookmarks.View
	err := p.withBookmarkCard(ctx, change.CardID, func(ctx context.Context) error {
		var err error
		result, err = p.saveBookmark(ctx, change)
		return err
	})
	if err != nil {
		return bookmarks.View{}, err
	}
	return result, nil
}

func (p *PlayerCards) SaveBookmarkObservations(ctx context.Context, points []bookmarks.Point) error {
	if len(points) == 0 {
		return ctx.Err()
	}
	ids := make([]string, 0)
	seen := make(map[string]bool)
	for _, point := range points {
		if !seen[point.CardID] {
			seen[point.CardID] = true
			ids = append(ids, point.CardID)
		}
	}
	return p.library.WithLibraryCards(ctx, ids, func(ctx context.Context, cards []LibraryCardAccess) error {
		allowed, _ := admittedCards(cards)
		return p.saveObservations(ctx, points, allowed)
	})
}

func (p *PlayerCards) BookmarkPoints(ctx context.Context) ([]bookmarks.Point, error) {
	result := make([]bookmarks.Point, 0)
	err := p.library.WithLibraryCards(ctx, nil, func(ctx context.Context, cards []LibraryCardAccess) error {
		_, ids := admittedCards(cards)
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		result, err = p.readBookmarkPoints(ctx, string(raw))
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
