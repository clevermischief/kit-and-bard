package storage

import (
	"context"
	"database/sql"
	"errors"
	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
)

// SaveVisibility commits the entire selection or none of it, preserving notes/pins.
func (s *Store) SaveVisibility(ctx context.Context, change library.VisibilityChange) (library.Annotations, error) {
	if !library.ValidVisibilityChange(change) {
		return library.Annotations{}, library.ErrAnnotationInvalid
	}
	if err := acquireLibrary(ctx, s.libraryGate); err != nil {
		return library.Annotations{}, err
	}
	defer releaseLibrary(s.libraryGate)
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return library.Annotations{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	result := library.Annotations{Cards: make([]library.AnnotationSummary, 0, len(change.Cards))}
	for _, card := range change.Cards {
		summary, err := saveCardVisibility(ctx, q, card, change.Visibility)
		if err != nil {
			return library.Annotations{}, err
		}
		result.Cards = append(result.Cards, summary)
	}
	if err := tx.Commit(); err != nil {
		return library.Annotations{}, err
	}
	return result, nil
}
func saveCardVisibility(ctx context.Context, q *librarydb.Queries, card library.CardRevision, visibility string) (library.AnnotationSummary, error) {
	old, err := q.CardAnnotation(ctx, card.CardID)
	if errors.Is(err, sql.ErrNoRows) {
		return library.AnnotationSummary{}, library.ErrCardMissing
	}
	if err != nil {
		return library.AnnotationSummary{}, err
	}
	if old.Revision != card.Revision {
		return library.AnnotationSummary{}, library.ErrAnnotationConflict
	}
	changed, err := q.SaveAnnotation(ctx, librarydb.SaveAnnotationParams{CardID: card.CardID, Pinned: old.Pinned, Notes: old.Notes, Visibility: visibility, ExpectedRevision: card.Revision})
	if err != nil {
		return library.AnnotationSummary{}, err
	}
	if changed != 1 {
		return library.AnnotationSummary{}, library.ErrAnnotationConflict
	}
	return library.AnnotationSummary{CardID: card.CardID, Pinned: old.Pinned == 1, HasNotes: old.Notes != "", Visibility: visibility, Revision: card.Revision + 1}, nil
}
