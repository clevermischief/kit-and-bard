package auth

import (
	"context"
	"log/slog"

	"kitandbard/internal/storage/tenantdb"
)

// LogValue prevents diagnostic logging of session machinery and password hashes.
func (*Service) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Sessions lists the administrator's unexpired browser sessions.
func (s *Service) Sessions(ctx context.Context, userID int64) ([]tenantdb.ListSessionsRow, error) {
	return s.store.ListSessions(ctx, tenantdb.ListSessionsParams{UserID: userID, ExpiresAt: s.now().Unix()})
}

// RevokeSession cannot remove another user's session.
func (s *Service) RevokeSession(ctx context.Context, userID int64, hash string) error {
	return s.store.RevokeOwnSession(ctx, tenantdb.RevokeOwnSessionParams{IDSha256: hash, UserID: userID})
}
