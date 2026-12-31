// Package shortcuts defines bounded per-player card launch suggestions.
package shortcuts

import (
	"errors"
	"kitandbard/internal/bookmarks"
)

var ErrUnavailable = errors.New("player shortcuts unavailable")

const Limit = 24

type Card struct {
	Bookmark   *bookmarks.Point `json:"bookmark,omitempty"`
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	CoverURL   string           `json:"cover_url"`
	ObservedAt int64            `json:"observed_at"`
}

type List struct {
	PlayerID string `json:"player_id"`
	Pinned   []Card `json:"pinned"`
	Recent   []Card `json:"recent"`
}

type Target struct{ PlayerID, CardID string }
