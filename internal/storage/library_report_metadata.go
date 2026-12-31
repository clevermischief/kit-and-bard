package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/history"
	"kitandbard/internal/storage/librarydb"
)

// LibraryReportMetadata exposes only cached library title/membership reads.
type LibraryReportMetadata struct{ read *sql.DB }

// LibraryReportMetadata borrows the selected library-compatible reader pool.
// Its queries use only library tables in either physical layout.
func (s *Store) LibraryReportMetadata() *LibraryReportMetadata {
	return &LibraryReportMetadata{read: s.tenant.read}
}

// ReadReportMetadata pins one library snapshot across bounded lookup batches.
// It deliberately preserves the prior reports' any-retained-card membership
// semantics, including archived cards; it never examines player visibility.
func (r *LibraryReportMetadata) ReadReportMetadata(ctx context.Context, ids []string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(ids) > history.ReportLimit {
		return nil, errors.New("report metadata selection exceeds limit")
	}
	result := make(map[string]string)
	if len(ids) == 0 {
		return result, nil
	}
	tx, err := r.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	for start := 0; start < len(ids); start += 256 {
		raw, err := json.Marshal(ids[start:min(start+256, len(ids))])
		if err != nil {
			return nil, err
		}
		rows, err := q.ReportCardMetadata(ctx, string(raw))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			result[row.CardID] = row.Title
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
