package auth

import (
	"context"
	"io"
	"log/slog"

	"kitandbard/internal/storage/tenantdb"
)

// PasswordChange is only accepted for a signed-in local administrator.
type PasswordChange struct {
	Current     string `json:"current"`
	Replacement string `json:"replacement"`
	IP          string `json:"-"`
}

func (PasswordChange) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// PasswordWriter revokes all sessions in the same commit that changes the password.
type PasswordWriter interface {
	ReplaceAdminPassword(context.Context, tenantdb.ReplaceAdminPasswordParams) error
}

// ChangePassword uses the login work budget and verifies the signed-in account.
func (s *Service) ChangePassword(ctx context.Context, user Principal, input PasswordChange) error {
	if user.Role != "admin" || len(input.Current) > 1024 || len(input.Replacement) > 1024 || input.Current == input.Replacement {
		return ErrRejected
	}
	if !s.limits.allow([]string{"change-ip:" + input.IP, "change-name:" + user.Name}, s.now()) {
		return ErrRejected
	}
	select {
	case s.work <- struct{}{}:
		defer func() { <-s.work }()
	case <-ctx.Done():
		return ctx.Err()
	}
	u, err := s.verify(ctx, Attempt{Name: user.Name, Password: input.Current}, false)
	if err != nil || u.ID != user.ID || u.Role != "admin" {
		return ErrRejected
	}
	return replacePassword(ctx, s.store, s.random, u, input.Replacement)
}

// RecoveryStore is available to the stopped-instance command only.
type RecoveryStore interface {
	PasswordWriter
	LocalAdmin(context.Context) (tenantdb.User, error)
	AdminCount(context.Context) (int64, error)
}

// RecoverPassword requires exclusive access to an installation with exactly one administrator.
func RecoverPassword(ctx context.Context, store RecoveryStore, random io.Reader, password string) error {
	count, err := store.AdminCount(ctx)
	if err != nil || count != 1 {
		return ErrRejected
	}
	u, err := store.LocalAdmin(ctx)
	if err != nil || u.Role != "admin" || verifyPassword(u.PasswordHash, password) {
		return ErrRejected
	}
	return replacePassword(ctx, store, random, u, password)
}

func replacePassword(ctx context.Context, store PasswordWriter, random io.Reader, user tenantdb.User, password string) error {
	hash, err := hashPassword(random, password)
	if err != nil {
		return ErrRejected
	}
	return store.ReplaceAdminPassword(ctx, tenantdb.ReplaceAdminPasswordParams{AdminID: user.ID, OldHash: user.PasswordHash, NewHash: hash})
}
