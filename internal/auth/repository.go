package auth

import (
	"context"

	"kitandbard/internal/storage/tenantdb"
)

// Users owns local administrator credentials, independently of provider grants.
type Users interface {
	PasswordWriter
	AdminCount(context.Context) (int64, error)
	UserByName(context.Context, string) (tenantdb.User, error)
	ClaimAdmin(context.Context, tenantdb.ClaimAdminParams) (tenantdb.User, error)
}

// Sessions owns issuance, verification and revocation of local browser sessions.
type Sessions interface {
	IssueAdminSession(context.Context, tenantdb.IssueAdminSessionParams) (int64, error)
	FindSession(context.Context, tenantdb.FindSessionParams) (tenantdb.FindSessionRow, error)
	TouchSession(context.Context, tenantdb.TouchSessionParams) (int64, error)
	DeleteSession(context.Context, string) error
	DeleteExpiredSessions(context.Context, int64) error
}

// SessionAdmin exposes only the signed-in administrator's session management.
type SessionAdmin interface {
	ListSessions(context.Context, tenantdb.ListSessionsParams) ([]tenantdb.ListSessionsRow, error)
	RevokeOwnSession(context.Context, tenantdb.RevokeOwnSessionParams) error
}

type persistence struct {
	Users
	Sessions
	SessionAdmin
}
