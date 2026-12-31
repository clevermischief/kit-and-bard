package storage

import (
	"context"
	"errors"

	"kitandbard/internal/cards"
	"kitandbard/internal/storage/playersdb"
	"kitandbard/internal/yoto"
)

func (s *Store) LoadCardTitles(ctx context.Context) ([]cards.Title, error) {
	rows, err := playersdb.New(s.tenant.read).LoadCardTitles(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]cards.Title, 0, len(rows))
	for _, row := range rows {
		result = append(result, cards.Title{ID: row.CardID, Name: row.Title, Version: row.VersionYoto, FetchedAt: row.FetchedAt})
	}
	return result, nil
}

func (s *Store) SaveCardTitle(ctx context.Context, title cards.Title) error {
	if !yoto.ValidCardID(title.ID) || !yoto.ValidCardTitle(title.Name) || !yoto.ValidCardVersion(title.Version) || title.FetchedAt < 0 {
		return errors.New("invalid card title cache entry")
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	if err := q.SaveCardTitle(ctx, playersdb.SaveCardTitleParams{CardID: title.ID, Title: title.Name, VersionYoto: title.Version, FetchedAt: title.FetchedAt}); err != nil {
		return err
	}
	if err := q.PruneCardTitles(ctx); err != nil {
		return err
	}
	return tx.Commit()
}
