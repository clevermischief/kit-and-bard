package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/listeners"
	"kitandbard/internal/storage/playersdb"
)

// Listener profiles, their favourites and card ratings belong to Players. The store
// does not validate names or references: the listener service does.

func (s *Store) ListenerOverview(ctx context.Context) (listeners.Overview, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return listeners.Overview{}, err
	}
	defer func() { _ = tx.Rollback() }()
	overview, err := loadListeners(ctx, playersdb.New(tx))
	if err != nil {
		return listeners.Overview{}, err
	}
	return overview, tx.Commit()
}

func loadListeners(ctx context.Context, q *playersdb.Queries) (listeners.Overview, error) {
	rows, err := q.ListenerProfiles(ctx)
	if err != nil {
		return listeners.Overview{}, err
	}
	links, err := q.ListenerPlayerLinks(ctx)
	if err != nil {
		return listeners.Overview{}, err
	}
	players := map[int64][]string{}
	for _, link := range links {
		players[link.ListenerID] = append(players[link.ListenerID], link.PlayerID)
	}
	overview := listeners.Overview{Listeners: make([]listeners.Listener, 0, len(rows)), Cards: []listeners.ListenerCard{}}
	for _, row := range rows {
		linked := players[row.ID]
		if linked == nil {
			linked = []string{}
		}
		overview.Listeners = append(overview.Listeners, listeners.Listener{ID: row.ID, Name: row.Name, Colour: row.Colour, Players: linked, Revision: row.Revision})
	}
	overview.Cards, err = loadListenerCards(ctx, q)
	return overview, err
}

// loadListenerCards joins ratings and favourites by card. A card with favourites always
// has a rating row, because both are saved together.
func loadListenerCards(ctx context.Context, q *playersdb.Queries) ([]listeners.ListenerCard, error) {
	ratings, err := q.CardRatings(ctx)
	if err != nil {
		return nil, err
	}
	favourites, err := q.ListenerFavourites(ctx)
	if err != nil {
		return nil, err
	}
	byCard := map[string][]int64{}
	for _, favourite := range favourites {
		byCard[favourite.CardID] = append(byCard[favourite.CardID], favourite.ListenerID)
	}
	cards := make([]listeners.ListenerCard, 0, len(ratings))
	for _, rating := range ratings {
		ids := byCard[rating.CardID]
		if ids == nil {
			ids = []int64{}
		}
		cards = append(cards, listeners.ListenerCard{CardID: rating.CardID, Listeners: ids, Stars: int(rating.Stars), Revision: rating.Revision})
	}
	return cards, nil
}

func (s *Store) CreateListener(ctx context.Context, p listeners.Listener) (listeners.Listener, error) {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return listeners.Listener{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.CountListenerProfiles(ctx)
	if err != nil {
		return listeners.Listener{}, err
	}
	if count >= listeners.MaxProfiles {
		return listeners.Listener{}, listeners.ErrTooMany
	}
	id, err := q.CreateListenerProfile(ctx, playersdb.CreateListenerProfileParams{Name: p.Name, Colour: p.Colour})
	if err != nil {
		return listeners.Listener{}, err
	}
	if err := linkListenerPlayers(ctx, q, id, p.Players); err != nil {
		return listeners.Listener{}, err
	}
	p.ID, p.Revision = id, 1
	return p, tx.Commit()
}

func (s *Store) UpdateListener(ctx context.Context, p listeners.Listener) (listeners.Listener, error) {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return listeners.Listener{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.UpdateListenerProfile(ctx, playersdb.UpdateListenerProfileParams{Name: p.Name, Colour: p.Colour, ID: p.ID, Revision: p.Revision})
	if err != nil {
		return listeners.Listener{}, err
	}
	if count != 1 {
		if _, err := q.ListenerProfile(ctx, p.ID); errors.Is(err, sql.ErrNoRows) {
			return listeners.Listener{}, listeners.ErrNotFound
		} else if err != nil {
			return listeners.Listener{}, err
		}
		return listeners.Listener{}, listeners.ErrConflict
	}
	if err := linkListenerPlayers(ctx, q, p.ID, p.Players); err != nil {
		return listeners.Listener{}, err
	}
	p.Revision++
	return p, tx.Commit()
}

func linkListenerPlayers(ctx context.Context, q *playersdb.Queries, id int64, players []string) error {
	if err := q.UnlinkListenerPlayers(ctx, id); err != nil {
		return err
	}
	for _, player := range players {
		if err := q.LinkListenerPlayer(ctx, playersdb.LinkListenerPlayerParams{ListenerID: id, PlayerID: player}); err != nil {
			return err
		}
	}
	return nil
}

// DeleteListener removes the profile; its player links and favourites go with it.
func (s *Store) DeleteListener(ctx context.Context, id int64) error {
	count, err := playersdb.New(s.tenant.write).DeleteListenerProfile(ctx, id)
	if err != nil {
		return err
	}
	if count == 0 {
		return listeners.ErrNotFound
	}
	return nil
}

// SaveListenerCard replaces a card's favourites and rating if its revision is current.
func (s *Store) SaveListenerCard(ctx context.Context, c listeners.ListenerCard) (listeners.ListenerCard, error) {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return listeners.ListenerCard{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	current, err := q.CardRatingRevision(ctx, c.CardID)
	if errors.Is(err, sql.ErrNoRows) {
		current, err = 0, nil
	}
	if err != nil {
		return listeners.ListenerCard{}, err
	}
	if current != c.Revision {
		return listeners.ListenerCard{}, listeners.ErrConflict
	}
	if err := q.ClearCardFavourites(ctx, c.CardID); err != nil {
		return listeners.ListenerCard{}, err
	}
	for _, listener := range c.Listeners {
		if err := addListenerFavourite(ctx, q, listener, c.CardID); err != nil {
			return listeners.ListenerCard{}, err
		}
	}
	if err := q.SaveCardRating(ctx, playersdb.SaveCardRatingParams{CardID: c.CardID, Stars: int64(c.Stars)}); err != nil {
		return listeners.ListenerCard{}, err
	}
	c.Revision = current + 1
	return c, tx.Commit()
}

func addListenerFavourite(ctx context.Context, q *playersdb.Queries, listener int64, card string) error {
	if _, err := q.ListenerProfile(ctx, listener); errors.Is(err, sql.ErrNoRows) {
		return listeners.ErrInvalid
	} else if err != nil {
		return err
	}
	count, err := q.CountListenerFavourites(ctx, playersdb.CountListenerFavouritesParams{ListenerID: listener, CardID: card})
	if err != nil {
		return err
	}
	if count >= listeners.MaxFavourites {
		return listeners.ErrFull
	}
	return q.AddListenerFavourite(ctx, playersdb.AddListenerFavouriteParams{ListenerID: listener, CardID: card})
}
