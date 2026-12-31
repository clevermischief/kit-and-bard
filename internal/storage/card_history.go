package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/cardhistory"
	"kitandbard/internal/icons"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

func appendRevision(ctx context.Context, q *studiodb.Queries, e cardhistory.Entry) error {
	d, err := cardhistory.Read(e.Body, e.CardID)
	if err != nil {
		return err
	}
	raw, err := cardhistory.Encode(d)
	if err != nil {
		return err
	}
	digest := cardhistory.Digest(raw)
	head, err := q.RevisionHead(ctx, e.CardID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if head.Digest == digest {
		return nil
	}
	if head.Revision == 0 && e.Source == "sync" {
		e.Source = "baseline"
	}
	if e.ChangedAt <= 0 {
		e.ChangedAt = 0
		if e.Source != "baseline" {
			e.ChangedAt = e.ObservedAt
		}
	}
	blob, err := cardhistory.Compress(raw)
	if err != nil {
		return err
	}
	if err = q.AddSnapshot(ctx, studiodb.AddSnapshotParams{Digest: digest, Compressed: blob, RawBytes: int64(len(raw))}); err != nil {
		return err
	}
	return q.RecordRevision(ctx, studiodb.RecordRevisionParams{CardID: e.CardID, Revision: head.Revision + 1, Digest: digest, Source: e.Source, ChangedAt: max(e.ChangedAt, 0), ObservedAt: e.ObservedAt, RestoredFrom: e.RestoredFrom, Title: cardhistory.Title(d)})
}

func (s *Store) RecordEdition(ctx context.Context, e cardhistory.Entry) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = appendRevision(ctx, studiodb.New(tx), e); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Editions(ctx context.Context, id string) ([]cardhistory.Revision, error) {
	rows, err := studiodb.New(s.tenant.read).RevisionTimeline(ctx, id)
	if err != nil {
		return nil, err
	}
	result := make([]cardhistory.Revision, 0, len(rows))
	for _, r := range rows {
		result = append(result, cardhistory.Revision{Number: r.Revision, Digest: r.Digest, Source: r.Source, ChangedAt: r.ChangedAt, ObservedAt: r.ObservedAt, RestoredFrom: r.RestoredFrom, Title: r.Title})
	}
	return result, nil
}

func (s *Store) Edition(ctx context.Context, id string, number int64) (json.RawMessage, error) {
	r, err := studiodb.New(s.tenant.read).ReadRevision(ctx, studiodb.ReadRevisionParams{CardID: id, Revision: number})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, studio.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return cardhistory.Expand(r.Compressed, r.RawBytes, r.Digest)
}

func (s *Store) HistoryBytes(ctx context.Context) (int64, error) {
	return studiodb.New(s.tenant.read).RevisionDiskBytes(ctx)
}

// Adopt existing undo copies in chronological order, then the current indexed body.
// The transaction makes conversion restartable, including the removal of converted text.
func migrateCardHistory(ctx context.Context, db *database) error {
	tx, err := db.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if err := importUndoRows(ctx, q); err != nil {
		return err
	}
	if err := importCurrentCards(ctx, q); err != nil {
		return err
	}
	return tx.Commit()
}

// OwnIconPlacements counts the chapter icon and each explicit, differing track icon.
func (s *Store) OwnIconPlacements(ctx context.Context) ([]icons.Icon, error) {
	rows, err := studiodb.New(s.tenant.read).CurrentOwnIconUses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]icons.Icon, 0, len(rows))
	for _, r := range rows {
		out = append(out, icons.Icon{Ref: r.Icon, Sources: icons.FromCards, Uses: []icons.Use{{CardID: r.CardID, CardTitle: r.CardTitle, Title: r.Title}}})
	}
	return out, nil
}

func importUndoRows(ctx context.Context, q *studiodb.Queries) error {
	for {
		rows, err := q.LegacyUndoHistory(ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, r := range rows {
			e := cardhistory.Entry{CardID: r.CardID, Body: []byte(r.Body), ChangedAt: r.SavedAt, ObservedAt: r.SavedAt, Source: "legacy"}
			if err := appendRevision(ctx, q, e); err != nil {
				return err
			}
			if err := q.DeleteMYOCardVersion(ctx, r.ID); err != nil {
				return err
			}
		}
	}
}

func importCurrentCards(ctx context.Context, q *studiodb.Queries) error {
	cursor := ""
	for {
		rows, err := q.UnseededCardBodies(ctx, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, c := range rows {
			e := cardhistory.Entry{CardID: c.CardID, Body: []byte(c.Body), ChangedAt: c.UpdatedAt, ObservedAt: c.IndexedAt, Source: "baseline"}
			if err := appendRevision(ctx, q, e); err != nil {
				return err
			}
			cursor = c.CardID
		}
	}
}
