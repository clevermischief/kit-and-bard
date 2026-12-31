package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/bookmarks"
	"kitandbard/internal/library"
	"kitandbard/internal/shortcuts"
	"kitandbard/internal/yoto"
)

type ShortcutSource interface {
	Shortcuts(context.Context, string, []string) (shortcuts.List, error)
	ShortcutAvailable(context.Context, shortcuts.Target) (bool, error)
}

func (a *accountHandlers) shortcutAccess(w http.ResponseWriter, r *http.Request) bool {
	if !a.libraryAccess(w, r) {
		return false
	}
	if a.opts.Shortcuts == nil || a.opts.Players == nil {
		apiError(w, 503, "shortcuts_unavailable")
		return false
	}
	if !visiblePlayer(a.opts.Players.Current(), r.PathValue("id")) {
		apiError(w, 404, "player_not_available")
		return false
	}
	return true
}

func (a *accountHandlers) playerShortcuts(w http.ResponseWriter, r *http.Request) {
	if !a.shortcutAccess(w, r) {
		return
	}
	version := a.opts.Vault.AuthorizationVersion()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	snapshot, err := a.opts.Library.Current(ctx)
	if err != nil {
		apiError(w, 503, "shortcuts_unavailable")
		return
	}
	snapshot.Cards = withoutEmbargoed(a.presentLibraryCards(ctx, snapshot.Cards), snapshot, a.giftHidden)
	result, err := a.opts.Shortcuts.Shortcuts(ctx, r.PathValue("id"), library.ShelfIDs(snapshot.Cards))
	if err != nil {
		shortcutError(w, err)
		return
	}
	if version != a.opts.Vault.AuthorizationVersion() {
		apiError(w, 409, "account_changed")
		return
	}
	if !a.shortcutAccess(w, r) {
		return
	}
	snapshot.Cards = withoutEmbargoed(snapshot.Cards, snapshot, a.giftHidden)
	result.Pinned = presentShortcuts(result.Pinned, snapshot.Cards)
	result.Recent = presentShortcuts(result.Recent, snapshot.Cards)
	if err := a.shortcutBookmarks(ctx, &result); err != nil {
		shortcutError(w, err)
		return
	}
	if version != a.opts.Vault.AuthorizationVersion() || !visiblePlayer(a.opts.Players.Current(), r.PathValue("id")) {
		apiError(w, 409, "shortcuts_changed")
		return
	}
	replyJSON(w, 200, result)
}

func (a *accountHandlers) shortcutBookmarks(ctx context.Context, result *shortcuts.List) error {
	if a.opts.Bookmarks == nil {
		return nil
	}
	points, err := a.opts.Bookmarks.BookmarkPoints(ctx)
	if err != nil {
		return err
	}
	byID := make(map[string]bookmarks.Point, len(points))
	for _, p := range points {
		byID[p.CardID] = p
	}
	for _, entries := range [][]shortcuts.Card{result.Pinned, result.Recent} {
		for i := range entries {
			if p, ok := byID[entries[i].ID]; ok {
				entries[i].Bookmark = &p
			}
		}
	}
	return nil
}

func presentShortcuts(entries []shortcuts.Card, cards []yoto.LibraryCard) []shortcuts.Card {
	available := make(map[string]yoto.LibraryCard, len(cards))
	for _, c := range cards {
		available[c.ID] = c
	}
	result := make([]shortcuts.Card, 0, len(entries))
	for _, c := range entries {
		if card, ok := available[c.ID]; ok {
			c.Title, c.CoverURL = card.Title, card.CoverURL
			result = append(result, c)
		}
	}
	return result
}

func (a *accountHandlers) playShortcut(w http.ResponseWriter, r *http.Request) {
	var input CardPlayRequest
	if !readJSON(w, r, &input) || !a.shortcutAccess(w, r) {
		return
	}
	if input.PlayerID != r.PathValue("id") || !yoto.ValidCardID(r.PathValue("card")) || input.ChapterKey != "" || input.TrackKey != "" {
		apiError(w, 400, "invalid_shortcut")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	allowed, err := a.opts.Shortcuts.ShortcutAvailable(ctx, shortcuts.Target{PlayerID: input.PlayerID, CardID: r.PathValue("card")})
	if err != nil {
		shortcutError(w, err)
		return
	}
	if !allowed || a.giftHidden(r.PathValue("card")) {
		apiError(w, 409, "shortcut_changed")
		return
	}
	a.startLibraryCard(w, r.WithContext(ctx), input, r.PathValue("card"))
}

func shortcutError(w http.ResponseWriter, err error) {
	if errors.Is(err, shortcuts.ErrUnavailable) {
		apiError(w, 404, "player_not_available")
		return
	}
	apiError(w, 503, "shortcuts_unavailable")
}
