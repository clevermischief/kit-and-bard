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

// Pixel Lab drawings in the Studio store, revision-checked like drafts.

func (s *Store) CreateDrawing(ctx context.Context, now time.Time, d studio.Drawing) (studio.Drawing, error) {
	doc, err := json.Marshal(d.Doc)
	if err != nil {
		return studio.Drawing{}, err
	}
	id, err := studiodb.New(s.tenant.write).CreateDrawing(ctx, studiodb.CreateDrawingParams{Name: d.Name, Kind: d.Kind, Doc: string(doc),
		Preview: d.Preview, Now: now.UnixMilli()})
	if err != nil {
		return studio.Drawing{}, err
	}
	d.ID, d.Revision, d.UpdatedAt = id, 1, time.UnixMilli(now.UnixMilli())
	return d, nil
}

func (s *Store) Drawing(ctx context.Context, id int64) (studio.Drawing, error) {
	row, err := studiodb.New(s.tenant.read).Drawing(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Drawing{}, studio.ErrNotFound
	}
	if err != nil {
		return studio.Drawing{}, err
	}
	d := studio.Drawing{ID: row.ID, Revision: row.Revision, Name: row.Name, Kind: row.Kind, Preview: row.Preview, UpdatedAt: time.UnixMilli(row.UpdatedAt)}
	if err := json.Unmarshal([]byte(row.Doc), &d.Doc); err != nil {
		return studio.Drawing{}, errors.New("invalid Pixel Lab drawing")
	}
	return d, nil
}

func (s *Store) Drawings(ctx context.Context, limit int) ([]studio.Drawing, error) {
	rows, err := studiodb.New(s.tenant.read).ListDrawings(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	list := make([]studio.Drawing, 0, len(rows))
	for _, row := range rows {
		list = append(list, studio.Drawing{ID: row.ID, Revision: row.Revision, Name: row.Name, Kind: row.Kind, Preview: row.Preview,
			UpdatedAt: time.UnixMilli(row.UpdatedAt)})
	}
	return list, nil
}

func (s *Store) UpdateDrawing(ctx context.Context, now time.Time, d studio.Drawing) (studio.Drawing, error) {
	doc, err := json.Marshal(d.Doc)
	if err != nil {
		return studio.Drawing{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return studio.Drawing{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	n, err := q.UpdateDrawing(ctx, studiodb.UpdateDrawingParams{Name: d.Name, Kind: d.Kind, Doc: string(doc), Preview: d.Preview,
		Now: now.UnixMilli(), ID: d.ID, Revision: d.Revision})
	if err == nil && n == 0 {
		err = drawingMissing(ctx, q, d.ID)
	}
	if err != nil {
		return studio.Drawing{}, err
	}
	d.Revision++
	d.UpdatedAt = time.UnixMilli(now.UnixMilli())
	return d, tx.Commit()
}

func (s *Store) DeleteDrawing(ctx context.Context, id, revision int64) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	n, err := q.DeleteDrawing(ctx, studiodb.DeleteDrawingParams{ID: id, Revision: revision})
	if err == nil && n == 0 {
		err = drawingMissing(ctx, q, id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DrawingCount(ctx context.Context) (int, error) {
	n, err := studiodb.New(s.tenant.read).DrawingCount(ctx)
	return int(n), err
}

// drawingMissing tells a changed drawing from a deleted one after a guarded write touched
// no row.
func drawingMissing(ctx context.Context, q *studiodb.Queries, id int64) error {
	n, err := q.DrawingExists(ctx, id)
	switch {
	case err != nil:
		return err
	case n == 0:
		return studio.ErrNotFound
	default:
		return studio.ErrConflict
	}
}
