package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/history"
)

// ReportMetadata is consumed only after Players has selected visible records and
// retained context. Presence in the result means a card can be inspected. The
// contract contains cached titles only, without playback dates or upstream work.
type ReportMetadata interface {
	ReadReportMetadata(context.Context, []string) (map[string]string, error)
}

// PlayerReports reads Players state and explicitly composes library metadata.
// The two reads have separate snapshot boundaries even in the combined layout.
type PlayerReports struct {
	read     *sql.DB
	metadata ReportMetadata
}

// PlayerReports borrows the selected Players-compatible reader pool.
// The queries are compiled against the isolated Players schema.
func (s *Store) PlayerReports(metadata ReportMetadata) *PlayerReports {
	return &PlayerReports{read: s.tenant.read, metadata: metadata}
}

// reportTitles deduplicates only admitted card IDs. It never accepts additional
// rows from the metadata reader, and an empty selection performs no metadata I/O.
func (r *PlayerReports) reportTitles(ctx context.Context, ids []string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]bool)
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return map[string]string{}, nil
	}
	if len(unique) > history.ReportLimit {
		return nil, errors.New("report metadata selection exceeds limit")
	}
	if r.metadata == nil {
		return nil, errors.New("report metadata reader is required")
	}
	titles, err := r.metadata.ReadReportMetadata(ctx, unique)
	if err != nil {
		return nil, err
	}
	return titles, ctx.Err()
}
