package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

// Covers made in Studio, with the pictures they are made from.

// SaveCover keeps a new cover. Its pictures must be here already; studio.ErrCoverInvalid if not.
func (s *Store) SaveCover(ctx context.Context, now time.Time, c studio.Cover) (int64, error) {
	design, err := json.Marshal(c.Design)
	if err != nil {
		return 0, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	for _, p := range c.Design.Pictures {
		n, err := q.TouchCoverPicture(ctx, studiodb.TouchCoverPictureParams{UsedAt: now.UnixMilli(), Sha256: p.Picture})
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, studio.ErrCoverInvalid
		}
	}
	id, err := q.SaveCover(ctx, studiodb.SaveCoverParams{Design: string(design), ContentType: c.Image.ContentType, Image: c.Image.Data, CreatedAt: now.UnixMilli()})
	if err != nil {
		return 0, err
	}
	if look, ok := c.Design.Series(); ok {
		if err := saveCoverSeries(ctx, q, now, look); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// saveCoverSeries remembers how a series was marked, for its next book.
func saveCoverSeries(ctx context.Context, q *studiodb.Queries, now time.Time, look studio.CoverSeries) error {
	raw, err := json.Marshal(look)
	if err != nil {
		return err
	}
	return q.SaveCoverSeries(ctx, studiodb.SaveCoverSeriesParams{NameKey: studio.SeriesKey(look.Name), Look: string(raw), UsedAt: now.UnixMilli()})
}

func (s *Store) CoverSeries(ctx context.Context, limit int) ([]studio.CoverSeries, error) {
	rows, err := studiodb.New(s.tenant.read).ListCoverSeries(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	looks := make([]studio.CoverSeries, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row), &looks[i]); err != nil {
			return nil, errors.New("invalid cover series")
		}
	}
	return looks, nil
}

func (s *Store) Cover(ctx context.Context, id int64) (studio.Cover, error) {
	row, err := studiodb.New(s.tenant.read).Cover(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Cover{}, studio.ErrNotFound
	}
	if err != nil {
		return studio.Cover{}, err
	}
	c := studio.Cover{ID: row.ID, Image: studio.CoverFile{ContentType: row.ContentType, Data: row.Image}, SentTo: row.SentTo}
	if err := json.Unmarshal([]byte(row.Design), &c.Design); err != nil {
		return studio.Cover{}, errors.New("invalid cover design")
	}
	return c, nil
}

// CoverSentTo is the newest cover kept here that Yoto has at url, or studio.ErrNotFound.
func (s *Store) CoverSentTo(ctx context.Context, url string) (int64, error) {
	id, err := studiodb.New(s.tenant.read).CoverSentTo(ctx, url)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, studio.ErrNotFound
	}
	return id, err
}

func (s *Store) SetCoverSent(ctx context.Context, id int64, url string) error {
	n, err := studiodb.New(s.tenant.write).SetCoverSent(ctx, studiodb.SetCoverSentParams{SentTo: url, ID: id})
	if err == nil && n == 0 {
		return studio.ErrNotFound
	}
	return err
}

func (s *Store) SaveCoverPicture(ctx context.Context, now time.Time, sha256 string, f studio.CoverFile) error {
	return studiodb.New(s.tenant.write).SaveCoverPicture(ctx, studiodb.SaveCoverPictureParams{Sha256: sha256, ContentType: f.ContentType, Data: f.Data, UsedAt: now.UnixMilli()})
}

func (s *Store) CoverPicture(ctx context.Context, sha256 string) (studio.CoverFile, error) {
	row, err := studiodb.New(s.tenant.read).CoverPicture(ctx, sha256)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.CoverFile{}, studio.ErrNotFound
	}
	return studio.CoverFile{ContentType: row.ContentType, Data: row.Data}, err
}

// PruneCovers removes covers from before the given time that no draft holds and no card was
// made with, then the pictures nothing uses.
func (s *Store) PruneCovers(ctx context.Context, before time.Time) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if err := q.PruneCovers(ctx, before.UnixMilli()); err != nil {
		return err
	}
	if err := q.PruneCoverPictures(ctx, before.UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
