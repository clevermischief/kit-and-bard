package storage

import (
	"context"

	"kitandbard/internal/storage/foundationdb"
	"kitandbard/internal/storage/tenantdb"
)

// ListSessions exposes only the requesting user's hashes and timestamps.
func (s *Store) ListSessions(ctx context.Context, arg tenantdb.ListSessionsParams) ([]tenantdb.ListSessionsRow, error) {
	rows, err := foundationdb.New(s.tenant.read).ListSessions(ctx, foundationdb.ListSessionsParams(arg))
	if err != nil {
		return nil, err
	}
	result := make([]tenantdb.ListSessionsRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, tenantdb.ListSessionsRow(row))
	}
	return result, nil
}

// RevokeOwnSession combines ownership and deletion in one statement.
func (s *Store) RevokeOwnSession(ctx context.Context, arg tenantdb.RevokeOwnSessionParams) error {
	return foundationdb.New(s.tenant.write).RevokeOwnSession(ctx, foundationdb.RevokeOwnSessionParams(arg))
}
