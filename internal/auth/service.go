// Package auth implements the local household password and session boundary.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"

	"kitandbard/internal/storage/tenantdb"
)

const sessionLife = 30 * 24 * time.Hour

// ErrRejected deliberately does not distinguish unknown names, codes or passwords.
var ErrRejected = errors.New("authentication rejected")

// Options makes clock and randomness explicit for deterministic tests.
type Options struct {
	Users        Users
	Sessions     Sessions
	SessionAdmin SessionAdmin
	Random       io.Reader
	Now          func() time.Time
}

// Service owns local credential verification and session issuance.
type Service struct {
	store     persistence
	random    io.Reader
	now       func() time.Time
	claimHash string
	dummyHash string
	limits    limiter
	work      chan struct{} // Bounds concurrent Argon2 memory to 2 * 19 MiB.
}

// New returns a setup code only when no admin exists. The caller displays that
// code once in the local startup log; only its hash remains in Service.
func New(ctx context.Context, opts Options) (*Service, string, error) {
	if opts.Users == nil || opts.Sessions == nil || opts.SessionAdmin == nil || opts.Random == nil || opts.Now == nil {
		return nil, "", errors.New("authentication dependencies are required")
	}
	s := &Service{store: persistence{opts.Users, opts.Sessions, opts.SessionAdmin}, random: opts.Random, now: opts.Now,
		limits: limiter{entries: make(map[string]bucket)}, work: make(chan struct{}, 2)}
	var err error
	s.dummyHash, err = hashPassword(opts.Random, "dummy-password-not-a-login")
	if err != nil {
		return nil, "", err
	}
	count, err := s.store.AdminCount(ctx)
	if err != nil || count != 0 {
		return s, "", err
	}
	code, err := randomToken(opts.Random)
	if err != nil {
		return nil, "", err
	}
	s.claimHash = digest(code)
	return s, code, nil
}

// Attempt contains browser-supplied credentials and a trusted socket peer IP.
type Attempt struct {
	Name      string `json:"name"`
	Password  string `json:"password"`
	SetupCode string `json:"setup_code"`
	IP        string `json:"-"`
}

// LogValue redacts passwords and setup codes.
func (Attempt) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Principal has no credentials and may be returned to the browser.
type Principal struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// Login checks or claims a local user and returns a fresh opaque session token.
func (s *Service) Login(ctx context.Context, attempt Attempt, claim bool) (string, error) {
	attempt.Name = strings.ToLower(strings.TrimSpace(attempt.Name))
	if len(attempt.Name) < 1 || len(attempt.Name) > 80 || len(attempt.Password) > 1024 {
		return "", ErrRejected
	}
	if !s.limits.allow([]string{"ip:" + attempt.IP, "name:" + attempt.Name}, s.now()) {
		return "", ErrRejected
	}
	select {
	case s.work <- struct{}{}:
		defer func() { <-s.work }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	u, err := s.verify(ctx, attempt, claim)
	if err != nil || u.Role != "admin" {
		return "", ErrRejected
	}
	return s.issue(ctx, u)
}

func (s *Service) verify(ctx context.Context, attempt Attempt, claim bool) (tenantdb.User, error) {
	if claim {
		if s.claimHash == "" || subtle.ConstantTimeCompare([]byte(digest(attempt.SetupCode)), []byte(s.claimHash)) != 1 {
			return tenantdb.User{}, ErrRejected
		}
		hash, err := hashPassword(s.random, attempt.Password)
		if err != nil {
			return tenantdb.User{}, err
		}
		return s.store.ClaimAdmin(ctx, tenantdb.ClaimAdminParams{Name: attempt.Name, PasswordHash: hash})
	}
	u, err := s.store.UserByName(ctx, attempt.Name)
	hash := u.PasswordHash
	if errors.Is(err, sql.ErrNoRows) {
		hash = s.dummyHash // Unknown users still pay the same password work cost.
	}
	valid := verifyPassword(hash, attempt.Password)
	if err != nil || !valid {
		return tenantdb.User{}, ErrRejected
	}
	return u, nil
}

func (s *Service) issue(ctx context.Context, user tenantdb.User) (string, error) {
	token, err := randomToken(s.random)
	if err != nil {
		return "", err
	}
	now := s.now()
	if err := s.store.DeleteExpiredSessions(ctx, now.Unix()); err != nil {
		return "", err
	}
	n, err := s.store.IssueAdminSession(ctx, tenantdb.IssueAdminSessionParams{
		VerifiedHash: user.PasswordHash,
		IDSha256:     digest(token), UserID: user.ID, CreatedAt: now.Unix(), ExpiresAt: now.Add(sessionLife).Unix(),
	})
	if err != nil {
		return "", errors.New("cannot create session")
	}
	if n != 1 {
		return "", ErrRejected
	}
	return token, nil
}

// Identify checks expiry and revocation before extending the sliding lifetime.
func (s *Service) Identify(ctx context.Context, token string) (Principal, error) {
	if len(token) != 64 {
		return Principal{}, ErrRejected
	}
	now := s.now()
	u, err := s.store.FindSession(ctx, tenantdb.FindSessionParams{IDSha256: digest(token), ExpiresAt: now.Unix()})
	if err != nil || u.Role != "admin" {
		return Principal{}, ErrRejected
	}
	n, err := s.store.TouchSession(ctx, tenantdb.TouchSessionParams{
		IDSha256: digest(token), ExpiresAt: now.Add(sessionLife).Unix(), ExpiresAt_2: now.Unix(),
	})
	if err != nil || n != 1 {
		return Principal{}, ErrRejected
	}
	return Principal{ID: u.ID, Name: u.Name, Role: u.Role}, nil
}

// Logout revokes the presented session server-side.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, digest(token))
}

// NeedsClaim reports setup state without revealing the setup code.
func (s *Service) NeedsClaim(ctx context.Context) (bool, error) {
	n, err := s.store.AdminCount(ctx)
	return n == 0, err
}

func randomToken(random io.Reader) (string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(random, buf); err != nil {
		return "", errors.New("cannot generate session credential")
	}
	return hex.EncodeToString(buf), nil
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
