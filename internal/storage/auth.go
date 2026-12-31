package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/storage/foundationdb"
	"kitandbard/internal/storage/tenantdb"
)

// UserCount reports all retained user rows; admin claiming uses AdminCount.
func (s *Store) UserCount(ctx context.Context) (int64, error) {
	return foundationdb.New(s.tenant.read).UserCount(ctx)
}

// AdminCount ignores retained legacy member rows when deciding whether setup is needed.
func (s *Store) AdminCount(ctx context.Context) (int64, error) {
	return foundationdb.New(s.tenant.read).AdminCount(ctx)
}

// UserByName reads a local user, including the password hash for verification.
func (s *Store) UserByName(ctx context.Context, name string) (tenantdb.User, error) {
	row, err := foundationdb.New(s.tenant.read).UserByName(ctx, name)
	return tenantdb.User(row), err
}

// ClaimAdmin inserts only if no user exists; the SQL statement serializes claims.
func (s *Store) ClaimAdmin(ctx context.Context, arg tenantdb.ClaimAdminParams) (tenantdb.User, error) {
	row, err := foundationdb.New(s.tenant.write).ClaimAdmin(ctx, foundationdb.ClaimAdminParams(arg))
	return tenantdb.User(row), err
}

// AddMember creates a household member; callers must enforce administrator access.
func (s *Store) AddMember(ctx context.Context, arg tenantdb.AddMemberParams) (tenantdb.User, error) {
	row, err := foundationdb.New(s.tenant.write).AddMember(ctx, foundationdb.AddMemberParams(arg))
	return tenantdb.User(row), err
}

// CreateSession persists a token hash only.
func (s *Store) CreateSession(ctx context.Context, arg tenantdb.CreateSessionParams) error {
	return foundationdb.New(s.tenant.write).CreateSession(ctx, foundationdb.CreateSessionParams(arg))
}

// FindSession looks up an unexpired session without exposing password hashes.
func (s *Store) FindSession(ctx context.Context, arg tenantdb.FindSessionParams) (tenantdb.FindSessionRow, error) {
	row, err := foundationdb.New(s.tenant.read).FindSession(ctx, foundationdb.FindSessionParams(arg))
	return tenantdb.FindSessionRow(row), err
}

// TouchSession extends only a session that has not been revoked or expired.
func (s *Store) TouchSession(ctx context.Context, arg tenantdb.TouchSessionParams) (int64, error) {
	return foundationdb.New(s.tenant.write).TouchSession(ctx, foundationdb.TouchSessionParams(arg))
}

// DeleteSession revokes a session immediately.
func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	return foundationdb.New(s.tenant.write).DeleteSession(ctx, hash)
}

// DeleteExpiredSessions bounds session storage during login.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now int64) error {
	return foundationdb.New(s.tenant.write).DeleteExpiredSessions(ctx, now)
}

// LocalAdmin is for recovery under the offline process lock.
func (s *Store) LocalAdmin(ctx context.Context) (tenantdb.User, error) {
	u, err := foundationdb.New(s.tenant.read).LocalAdmin(ctx)
	return tenantdb.User(u), err
}

// ReplaceAdminPassword compares the verified hash and invalidates every session in one commit.
func (s *Store) ReplaceAdminPassword(ctx context.Context, arg tenantdb.ReplaceAdminPasswordParams) error {
	return s.credentialWrite(ctx, func(tx *sql.Tx) error {
		q := foundationdb.New(tx)
		count, err := q.ReplaceAdminPassword(ctx, foundationdb.ReplaceAdminPasswordParams(arg))
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("administrator credential changed")
		}
		return q.RevokeAdminSessions(ctx, arg.AdminID)
	})
}

// IssueAdminSession refuses a login that verified a password replaced while Argon2 was running.
func (s *Store) IssueAdminSession(ctx context.Context, arg tenantdb.IssueAdminSessionParams) (int64, error) {
	return foundationdb.New(s.tenant.write).IssueAdminSession(ctx, foundationdb.IssueAdminSessionParams(arg))
}
