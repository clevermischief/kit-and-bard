package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"kitandbard/internal/shortcuts"
	"kitandbard/internal/storage/playersdb"
)

func (p *PlayerCards) Shortcuts(ctx context.Context, player string, shelf []string) (shortcuts.List, error) {
	visible, err := playersdb.New(p.read).ShortcutPlayer(ctx, player)
	if err != nil {
		return shortcuts.List{}, err
	}
	if !visible {
		return shortcuts.List{}, shortcuts.ErrUnavailable
	}
	var result shortcuts.List
	err = p.library.WithLibraryCards(ctx, shelf, func(ctx context.Context, cards []LibraryCardAccess) error {
		if shelf != nil {
			byID, _ := admittedCards(cards)
			ordered := make([]LibraryCardAccess, 0, len(cards))
			for _, id := range shelf {
				if card, ok := byID[id]; ok {
					ordered = append(ordered, card)
				}
			}
			cards = ordered
		}
		var err error
		result, err = p.shortcutSnapshot(ctx, player, cards)
		return err
	})
	if err != nil {
		return shortcuts.List{}, err
	}
	return result, nil
}

func (p *PlayerCards) shortcutSnapshot(ctx context.Context, player string, cards []LibraryCardAccess) (shortcuts.List, error) {
	tx, err := p.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return shortcuts.List{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	visible, err := q.ShortcutPlayer(ctx, player)
	if err != nil {
		return shortcuts.List{}, err
	}
	if !visible {
		return shortcuts.List{}, shortcuts.ErrUnavailable
	}
	result := shortcuts.List{PlayerID: player, Pinned: []shortcuts.Card{}, Recent: []shortcuts.Card{}}
	// Favourites are the household's and those of the listeners who use this player.
	listened, err := q.PlayerListenerFavourites(ctx, player)
	if err != nil {
		return shortcuts.List{}, err
	}
	eligible := make([]LibraryCardAccess, 0, len(cards))
	for _, card := range cards {
		if !card.Archived {
			eligible = append(eligible, card)
		}
	}
	result.Pinned = favouriteShortcuts(eligible, listened)
	byID, ids := admittedCards(eligible)
	raw, err := json.Marshal(ids)
	if err != nil {
		return shortcuts.List{}, err
	}
	recent, err := q.RecentShortcuts(ctx, playersdb.RecentShortcutsParams{PlayerID: player, CardIds: string(raw)})
	if err != nil {
		return shortcuts.List{}, err
	}
	for _, row := range recent {
		result.Recent = append(result.Recent, shortcuts.Card{ID: row.CardID, Title: byID[row.CardID].Title, ObservedAt: row.ObservedAt})
	}
	return result, tx.Commit()
}

// favouriteShortcuts lists the favourites of this player's listeners first, then the
// household's, so household favourites cannot crowd theirs out of the limit.
func favouriteShortcuts(cards []LibraryCardAccess, listened []string) []shortcuts.Card {
	theirs := make(map[string]bool, len(listened))
	for _, id := range listened {
		theirs[id] = true
	}
	first, rest := []shortcuts.Card{}, []shortcuts.Card{}
	for _, card := range cards {
		switch {
		case theirs[card.ID]:
			first = append(first, shortcuts.Card{ID: card.ID, Title: card.Title})
		case card.Pinned:
			rest = append(rest, shortcuts.Card{ID: card.ID, Title: card.Title})
		}
	}
	all := append(first, rest...)
	return all[:min(len(all), shortcuts.Limit)]
}

func (p *PlayerCards) ShortcutAvailable(ctx context.Context, target shortcuts.Target) (bool, error) {
	visible, err := playersdb.New(p.read).ShortcutPlayer(ctx, target.PlayerID)
	if err != nil || !visible {
		return false, err
	}
	allowed := false
	err = p.library.WithLibraryCards(ctx, []string{target.CardID}, func(ctx context.Context, cards []LibraryCardAccess) error {
		for _, card := range cards {
			if card.ID == target.CardID && !card.Archived {
				var err error
				allowed, err = playersdb.New(p.read).ShortcutAvailable(ctx, playersdb.ShortcutAvailableParams{PlayerID: target.PlayerID, CardID: target.CardID, Pinned: boolInt(card.Pinned)})
				return err
			}
		}
		return nil
	})
	return allowed, err
}
