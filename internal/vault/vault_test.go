package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/storage"
	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/yoto"
)

type refreshFunc func(context.Context, time.Time, string) (yoto.Token, error)

func (f refreshFunc) Refresh(ctx context.Context, now time.Time, token string) (yoto.Token, error) {
	return f(ctx, now, token)
}

type failingRepository struct {
	*storage.Store
	marker, save, invalidate bool
}

func (r *failingRepository) BeginRefresh(ctx context.Context) error {
	if r.marker {
		return errors.New("disk failure")
	}
	return r.Store.BeginRefresh(ctx)
}

func (r *failingRepository) SaveAccount(ctx context.Context, p tenantdb.SaveAccountParams) error {
	if r.save {
		return errors.New("disk failure")
	}
	return r.Store.SaveAccount(ctx, p)
}

func (r *failingRepository) RequireSignIn(ctx context.Context) error {
	if r.invalidate {
		return errors.New("disk failure")
	}
	return r.Store.RequireSignIn(ctx)
}

func vaultFixture(t *testing.T, f refreshFunc) (*storage.Store, Options) {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return store, Options{Repository: store, OAuth: f, Key: bytes.Repeat([]byte{7}, 32),
		Random: rand.Reader, ClientID: "test-client", Redirect: "https://example.test/yoto/callback"}
}

func initialPair(now time.Time) yoto.Token {
	return yoto.Token{AccessToken: "initial-access-secret", RefreshToken: "initial-refresh-secret", Expiry: now.Add(time.Minute)}
}

func TestConcurrentRefreshPersistsBeforeReturningAndNeverStoresAccess(t *testing.T) {
	now := time.Unix(1800000000, 0)
	var calls atomic.Int32
	var store *storage.Store
	refresh := refreshFunc(func(ctx context.Context, at time.Time, secret string) (yoto.Token, error) {
		calls.Add(1)
		state, err := store.Account(ctx)
		if err != nil || state.RefreshInProgress != 1 || secret != "initial-refresh-secret" {
			t.Errorf("refresh was not durably marked: %v", err)
		}
		return yoto.Token{AccessToken: "new-access-secret", RefreshToken: "new-refresh-secret", Expiry: at.Add(time.Hour)}, nil
	})
	var opts Options
	store, opts = vaultFixture(t, refresh)
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Go(func() {
			assertAccessCommitted(t, store, v, now.Add(2*time.Minute))
		})
	}
	wg.Wait()
	if v.AuthorizationVersion() != 1 {
		t.Fatal("ordinary refresh changed the explicit sign-in version")
	}
	if calls.Load() != 1 {
		t.Fatalf("refresh called %d times", calls.Load())
	}
	state, err := store.Account(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(state.RefreshCipher, []byte("secret")) {
		t.Error("unencrypted credential")
	}
	secret, err := v.unseal(state.RefreshCipher)
	if err != nil || secret != "new-refresh-secret" {
		t.Fatal("new refresh token was not persisted")
	}
	var logs bytes.Buffer
	slog.New(slog.NewTextHandler(&logs, nil)).Info("redaction", "vault", v, "row", state, "pair", initialPair(now))
	if bytes.Contains(logs.Bytes(), []byte("secret")) {
		t.Error("secret leaked into log")
	}
}

func TestRefreshCommitFailureRecoversWithoutReplay(t *testing.T) {
	var calls atomic.Int32
	store, opts := vaultFixture(t, func(_ context.Context, now time.Time, _ string) (yoto.Token, error) {
		calls.Add(1)
		return yoto.Token{AccessToken: "new", RefreshToken: "rotated", Expiry: now.Add(time.Hour)}, nil
	})
	repo := &failingRepository{Store: store}
	opts.Repository = repo
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	repo.save, repo.invalidate = true, true // Crash-equivalent state: only the marker survives.
	pair, err := v.Access(t.Context(), now.Add(time.Minute))
	if !errors.Is(err, yoto.ErrSignInRequired) || pair.AccessToken != "" {
		t.Fatal("uncommitted token exposed")
	}
	opts.Repository = store
	v, err = New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Access(t.Context(), now.Add(time.Minute)); !errors.Is(err, yoto.ErrSignInRequired) {
		t.Fatal("restart tried an uncertain credential")
	}
	if calls.Load() != 1 {
		t.Fatal("credential replayed after restart")
	}
	state, err := store.Account(t.Context())
	if err != nil || state.Status != "needs_sign_in" || len(state.RefreshCipher) != 0 {
		t.Fatal("restart did not invalidate")
	}
}

func TestMarkerFailureStopsNetworkAndWrongKeyFailsClosed(t *testing.T) {
	var calls atomic.Int32
	store, opts := vaultFixture(t, func(context.Context, time.Time, string) (yoto.Token, error) {
		calls.Add(1)
		return yoto.Token{}, errors.New("unexpected request")
	})
	repo := &failingRepository{Store: store}
	opts.Repository = repo
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	repo.marker = true
	if _, err := v.Access(t.Context(), now.Add(time.Minute)); err == nil {
		t.Fatal("marker failure ignored")
	}
	if calls.Load() != 0 {
		t.Fatal("network request without marker")
	}
	opts.Key = bytes.Repeat([]byte{8}, 32)
	if _, err := New(t.Context(), opts); err == nil {
		t.Fatal("wrong master key accepted")
	}
	state, err := store.Account(t.Context())
	if err != nil || state.Status != "ok" {
		t.Fatal("wrong-key attempt destroyed recoverable state")
	}
}

func TestAmbiguousRefreshNeverRetries(t *testing.T) {
	var calls atomic.Int32
	_, opts := vaultFixture(t, func(context.Context, time.Time, string) (yoto.Token, error) {
		calls.Add(1)
		return yoto.Token{}, context.DeadlineExceeded
	})
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := v.Access(t.Context(), now.Add(time.Minute)); !errors.Is(err, yoto.ErrSignInRequired) {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("ambiguous refresh retried")
	}
}

func TestAdmissionRejectionPreservesKnownUnspentCredentialWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	store, opts := vaultFixture(t, func(context.Context, time.Time, string) (yoto.Token, error) {
		calls.Add(1)
		return yoto.Token{}, &yoto.NotSentError{Cause: yoto.ErrRateLimited}
	})
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Access(t.Context(), now.Add(time.Minute)); !errors.Is(err, yoto.ErrRateLimited) {
		t.Fatal("admission failure lost")
	}
	if calls.Load() != 1 {
		t.Fatal("vault retried a rejected refresh automatically")
	}
	state, err := store.Account(t.Context())
	if err != nil || state.Status != "ok" || state.RefreshInProgress != 0 {
		t.Fatal("known-unsent refresh lost sign-in")
	}
	secret, err := v.unseal(state.RefreshCipher)
	if err != nil || secret != "initial-refresh-secret" {
		t.Fatal("unspent credential changed")
	}
}

func assertAccessCommitted(t *testing.T, store *storage.Store, v *Vault, now time.Time) {
	t.Helper()
	pair, err := v.Access(t.Context(), now)
	if err != nil || pair.AccessToken != "new-access-secret" || pair.RefreshToken != "" {
		t.Errorf("access returned wrong token: %v", err)
	}
	state, err := store.Account(t.Context())
	if err != nil || state.RefreshInProgress != 0 || state.Status != "ok" {
		t.Errorf("token exposed before commit: %v", err)
	}
}
