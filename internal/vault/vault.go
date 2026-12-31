// Package vault owns a household's encrypted single-use OAuth refresh credential.
package vault

import (
	"context"
	"crypto/cipher"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"time"

	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/yoto"
)

// Repository operations are atomic and durable before returning success.
type Repository interface {
	Account(context.Context) (tenantdb.YotoAccount, error)
	SaveAccount(context.Context, tenantdb.SaveAccountParams) error
	BeginRefresh(context.Context) error
	RequireSignIn(context.Context) error
	CancelUnsentRefresh(context.Context) error
}

// Disconnector is an optional Repository capability that forgets a grant locally.
type Disconnector interface {
	DisconnectAccount(context.Context) error
}

// Refresher never retries a single-use credential internally.
type Refresher interface {
	Refresh(context.Context, time.Time, string) (yoto.Token, error)
}

// Options binds credentials to the self-hoster's OAuth registration.
type Options struct {
	Repository   Repository
	OAuth        Refresher
	Key          []byte
	Random       io.Reader
	ClientID     string
	Redirect     string
	RefreshDelay func(time.Time) time.Duration // optional, local evidence only
	Logger       *slog.Logger
}

// LogValue prevents a master key in constructor options from reaching logs.
func (Options) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Vault serializes account operations with a cancellation-aware lock.
type Vault struct {
	refreshDelay   func(time.Time) time.Duration
	retryAfter     time.Time
	logger         *slog.Logger
	repo           Repository
	oauth          Refresher
	cipher         cipher.AEAD
	random         io.Reader
	clientID       string
	redirect       string
	lock           chan struct{}
	cached         yoto.Token // Access token and expiry only, never persisted.
	authorizations atomic.Uint64
}

// LogValue redacts all internal credentials and cryptographic material.
func (*Vault) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// New recovers an interrupted refresh without any network request.
func New(ctx context.Context, opts Options) (*Vault, error) {
	if opts.Repository == nil || opts.OAuth == nil || opts.Random == nil {
		return nil, errors.New("vault dependencies are required")
	}
	aead, err := newCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	v := &Vault{logger: opts.Logger, refreshDelay: opts.RefreshDelay, repo: opts.Repository, oauth: opts.OAuth, cipher: aead, random: opts.Random,
		clientID: opts.ClientID, redirect: opts.Redirect, lock: make(chan struct{}, 1)}
	state, err := v.repo.Account(ctx)
	if err != nil {
		return nil, err
	}
	if len(state.RefreshCipher) > 0 {
		if _, err := v.unseal(state.RefreshCipher); err != nil {
			return nil, err
		}
	}
	if state.RefreshInProgress != 0 || (state.Status == "ok" &&
		(state.ClientID != opts.ClientID || state.RedirectUri != opts.Redirect)) {
		reason := "registration_changed"
		if state.RefreshInProgress != 0 {
			reason = "interrupted_refresh"
		}
		if err := v.requireSignIn(ctx, reason); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (v *Vault) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case v.lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Status returns redacted connection state without refreshing the account.
func (v *Vault) Status(ctx context.Context) (string, error) {
	if err := v.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-v.lock }()
	a, err := v.repo.Account(ctx)
	if a.RefreshInProgress != 0 {
		return "needs_sign_in", err
	}
	return a.Status, err
}

// Put commits a newly authorized token pair before its access token becomes usable.
func (v *Vault) Put(ctx context.Context, now time.Time, pair yoto.Token) error {
	if err := v.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-v.lock }()
	if err := v.save(ctx, now, pair); err != nil {
		return err
	}
	v.authorizations.Add(1)
	return nil
}

// AuthorizationVersion changes after explicit sign-in or disconnect, never ordinary refresh.
// It is process-local lifecycle metadata and contains no account identifiers.
func (v *Vault) AuthorizationVersion() uint64 { return v.authorizations.Load() }

// Reconfigure swaps the active OAuth client registration at runtime.
// When the effective client ID or redirect URI changes on an active grant, it clears
// the cached access token and requires a fresh sign-in without replaying the old refresh token.
func (v *Vault) Reconfigure(ctx context.Context, oauth Refresher, clientID, redirect string) (bool, error) {
	if oauth == nil {
		return false, errors.New("oauth refresher is required")
	}
	if err := v.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-v.lock }()
	v.oauth = oauth
	if v.clientID == clientID && v.redirect == redirect {
		return false, nil
	}
	v.clientID = clientID
	v.redirect = redirect
	state, err := v.repo.Account(ctx)
	if err != nil {
		return false, err
	}
	if state.RefreshInProgress != 0 || state.Status == "ok" {
		if err := v.requireSignIn(ctx, "registration_changed"); err != nil {
			return false, err
		}
		v.cached = yoto.Token{}
		v.retryAfter = time.Time{}
		v.authorizations.Add(1)
		return true, nil
	}
	return false, nil
}

// Disconnect clears the cached access token and durably forgets the local refresh token,
// returning the grant to not_linked. Acquiring v.lock guarantees no refresh is in flight.
func (v *Vault) Disconnect(ctx context.Context) error {
	if err := v.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-v.lock }()
	d, ok := v.repo.(Disconnector)
	if !ok {
		return errors.New("account disconnect is not supported")
	}
	if err := d.DisconnectAccount(ctx); err != nil {
		return errors.New("cannot disconnect account")
	}
	v.cached = yoto.Token{}
	v.retryAfter = time.Time{}
	v.authorizations.Add(1)
	if v.logger != nil {
		v.logger.InfoContext(ctx, "account disconnected locally")
	}
	return nil
}

// RejectAccess handles a definite API 401 without retrying a credential. A late
// rejection cannot invalidate a newly refreshed token or a newer explicit login.
func (v *Vault) RejectAccess(ctx context.Context, rejected string, authorization uint64) error {
	if err := v.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-v.lock }()
	if authorization != v.authorizations.Load() || rejected == "" || rejected != v.cached.AccessToken {
		return nil
	}
	if err := v.requireSignIn(ctx, "access_rejected"); err != nil {
		return err
	}
	v.cached = yoto.Token{}
	return nil
}

func (v *Vault) save(ctx context.Context, now time.Time, pair yoto.Token) error {
	if pair.RefreshToken == "" || !pair.Valid(now, 0) {
		return errors.New("incomplete account authorization")
	}
	encrypted, err := v.seal(pair.RefreshToken)
	if err != nil {
		return err
	}
	if err := v.repo.SaveAccount(ctx, tenantdb.SaveAccountParams{
		RefreshCipher: encrypted, ClientID: v.clientID, RedirectUri: v.redirect,
		AccessExpiresAt: pair.Expiry.Unix(),
	}); err != nil {
		return errors.New("cannot commit account authorization")
	}
	v.retryAfter = time.Time{}
	v.cached = yoto.Token{AccessToken: pair.AccessToken, Expiry: pair.Expiry}
	return nil
}

// Access returns a usable token only after a successful durable refresh commit.
func (v *Vault) Access(ctx context.Context, now time.Time) (yoto.Token, error) {
	if err := v.acquire(ctx); err != nil {
		return yoto.Token{}, err
	}
	defer func() { <-v.lock }()
	if v.cached.Valid(now, 30*time.Second) {
		return v.cached, nil
	}
	return v.refresh(ctx, now)
}

func (v *Vault) refresh(ctx context.Context, now time.Time) (yoto.Token, error) {
	a, err := v.repo.Account(ctx)
	if err != nil {
		return yoto.Token{}, err
	}
	if a.Status != "ok" || a.RefreshInProgress != 0 {
		return yoto.Token{}, yoto.ErrSignInRequired
	}
	if delay := v.delay(now); delay > 0 {
		return yoto.Token{}, &yoto.DeferredError{Circuit: true, RetryAfter: delay}
	}
	secret, err := v.unseal(a.RefreshCipher)
	if err != nil {
		return yoto.Token{}, err
	}
	if err := v.repo.BeginRefresh(ctx); err != nil {
		return yoto.Token{}, err // No network I/O when the marker could not commit.
	}
	pair, err := v.oauth.Refresh(ctx, now, secret)
	if err != nil {
		return yoto.Token{}, v.refreshFailure(ctx, now, err)
	}
	if pair.RefreshToken == secret {
		return yoto.Token{}, v.endRefresh(ctx, "missing_rotation")
	}
	if err := v.save(ctx, now, pair); err != nil {
		return yoto.Token{}, v.endRefresh(ctx, "refresh_save_failed")
	}
	return v.cached, nil
}

// A short pause keeps simultaneous reconnects from all trying the same broken
// connection. No timer owns the credential. The next ordinary caller checks again.
func (v *Vault) delay(now time.Time) time.Duration {
	if v.retryAfter.After(now) {
		return v.retryAfter.Sub(now)
	}
	if v.refreshDelay != nil {
		return v.refreshDelay(now)
	}
	return 0
}

func (v *Vault) refreshFailure(ctx context.Context, now time.Time, err error) error {
	var unsent *yoto.NotSentError
	if errors.As(err, &unsent) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if clearErr := v.repo.CancelUnsentRefresh(cleanup); clearErr != nil {
			return v.endRefresh(ctx, "marker_cleanup_failed")
		}
		if unsent.BeforeBody && !errors.Is(err, context.Canceled) {
			v.retryAfter = now.Add(30 * time.Second)
		}
		return err
	}
	if errors.Is(err, yoto.ErrSignInRequired) {
		return v.endRefresh(ctx, "refresh_rejected")
	}
	return v.endRefresh(ctx, "refresh_unconfirmed")
}

// A failed cleanup still leaves the durable marker for startup recovery.
func (v *Vault) endRefresh(ctx context.Context, reason string) error {
	v.cached = yoto.Token{}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = v.requireSignIn(cleanup, reason)
	return yoto.ErrSignInRequired
}

func (v *Vault) requireSignIn(ctx context.Context, reason string) error {
	err := v.repo.RequireSignIn(ctx)
	if v.logger != nil {
		v.logger.WarnContext(ctx, "account needs sign-in", "reason", reason, "recorded", err == nil)
	}
	return err
}
