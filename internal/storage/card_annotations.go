package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
)

func (s *Store) LoadAnnotations(ctx context.Context) ([]library.AnnotationSummary, error) {
	rows, err := librarydb.New(s.tenant.read).LoadAnnotations(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]library.AnnotationSummary, 0, len(rows))
	for _, row := range rows {
		result = append(result, library.AnnotationSummary{Revision: row.Revision, Visibility: row.Visibility, CardID: row.CardID, Pinned: row.Pinned == 1, HasNotes: row.HasNotes})
	}
	return result, nil
}
func (s *Store) SaveAnnotation(ctx context.Context, a library.Annotation) (library.Annotation, error) {
	if !library.ValidAnnotation(a) {
		return library.Annotation{}, library.ErrAnnotationInvalid
	}
	if err := acquireLibrary(ctx, s.libraryGate); err != nil {
		return library.Annotation{}, err
	}
	defer releaseLibrary(s.libraryGate)
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return library.Annotation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	present, err := q.AnnotationCardPresent(ctx, a.CardID)
	if err != nil {
		return library.Annotation{}, err
	}
	if !present {
		return library.Annotation{}, library.ErrCardMissing
	}
	pinned := int64(0)
	if a.Pinned {
		pinned = 1
	}
	changed, err := q.SaveAnnotation(ctx, librarydb.SaveAnnotationParams{Visibility: a.Visibility, CardID: a.CardID, Pinned: pinned, Notes: a.Notes, ExpectedRevision: a.Revision})
	if err != nil {
		return library.Annotation{}, err
	}
	if changed != 1 {
		return library.Annotation{}, library.ErrAnnotationConflict
	}
	if err := tx.Commit(); err != nil {
		return library.Annotation{}, err
	}
	a.Revision++
	return a, nil
}

func (s *Store) Annotation(ctx context.Context, id string) (library.Annotation, error) {
	row, err := librarydb.New(s.tenant.read).CardAnnotation(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return library.Annotation{}, library.ErrCardMissing
	}
	if err != nil {
		return library.Annotation{}, err
	}
	return library.Annotation{Visibility: row.Visibility, CardID: row.CardID, Pinned: row.Pinned == 1, Notes: row.Notes, Revision: row.Revision}, nil
}
