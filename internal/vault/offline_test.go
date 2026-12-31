package vault

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

// Exercise the runtime admission client, net/http, OAuth and real marker writes.
// DNS fails before a socket exists, including without diagnostic evidence.
func TestOfflineRefreshPreservesGrantThroughRestart(t *testing.T) {
	ctx := t.Context()
	now := time.Unix(1800000000, 0)
	client := offlineClient(t, now)
	store, opts := vaultFixture(t, nil)
	opts.OAuth = yoto.OAuth{HTTP: client, ClientID: opts.ClientID, LoginBase: "https://login.invalid"}
	v, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(ctx, now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	before, err := store.Account(ctx)
	if err != nil {
		t.Fatal(err)
	}
	expired := now.Add(time.Minute)
	_, err = v.Access(ctx, expired)
	var unsent *yoto.NotSentError
	if !errors.As(err, &unsent) || !unsent.BeforeBody {
		t.Fatal("no proof of unsent refresh")
	}
	if _, err := v.Access(ctx, expired.Add(time.Second)); !errors.Is(err, yoto.ErrCircuitOpen) {
		t.Fatal("reconnect burst was not paused")
	}
	row, err := store.Account(ctx)
	if err != nil || row.Status != "ok" || row.RefreshInProgress != 0 || !bytes.Equal(row.RefreshCipher, before.RefreshCipher) {
		t.Fatal("lost the unspent grant")
	}
	opts.OAuth = refreshFunc(renewOfflineFixture)
	reopened, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Access(ctx, expired.Add(36*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func renewOfflineFixture(_ context.Context, now time.Time, secret string) (yoto.Token, error) {
	if secret != "initial-refresh-secret" {
		return yoto.Token{}, errors.New("wrong credential")
	}
	return yoto.Token{AccessToken: "access", RefreshToken: "rotated", Expiry: now.Add(time.Hour)}, nil
}

func TestKnownOutageSkipsMarkerAndResumesOnDemand(t *testing.T) {
	store, opts := vaultFixture(t, renewOfflineFixture)
	repo := &failingRepository{Store: store, marker: true}
	opts.Repository = repo
	offline := true
	opts.RefreshDelay = func(time.Time) time.Duration {
		if offline {
			return time.Minute
		}
		return 0
	}
	ctx, now := t.Context(), time.Unix(1800000000, 0)
	v, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(ctx, now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Access(ctx, now); err != nil {
		t.Fatal("still-valid access unavailable")
	}
	for _, d := range []time.Duration{time.Minute, 36 * time.Hour} {
		if _, err := v.Access(ctx, now.Add(d)); !errors.Is(err, yoto.ErrCircuitOpen) {
			t.Fatal("offline access attempted to write a marker")
		}
	}
	repo.marker = false
	offline = false
	if _, err := v.Access(ctx, now.Add(36*time.Hour+time.Second)); err != nil {
		t.Fatal(err)
	}
}

type failedCleanup struct{ Repository }

func (failedCleanup) CancelUnsentRefresh(context.Context) error { return errors.New("unavailable") }

func TestUnsentCleanupFailureAndSafeLog(t *testing.T) {
	store, opts := vaultFixture(t, func(context.Context, time.Time, string) (yoto.Token, error) {
		return yoto.Token{}, &yoto.NotSentError{Cause: errors.New("private upstream error")}
	})
	opts.Repository = failedCleanup{store}
	var log bytes.Buffer
	opts.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, now := t.Context(), time.Unix(1800000000, 0)
	v, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(ctx, now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Access(ctx, now.Add(time.Minute)); !errors.Is(err, yoto.ErrSignInRequired) {
		t.Fatal("failed cleanup kept grant usable")
	}
	if !strings.Contains(log.String(), "marker_cleanup_failed") || strings.Contains(log.String(), "private") || strings.Contains(log.String(), "secret") {
		t.Fatal("unsafe or missing reason")
	}
}

func offlineClient(t *testing.T, now time.Time) *http.Client {
	t.Helper()
	ctx := t.Context()
	transport := yoto.NewAPIHTTPClient().Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.DNSError{Err: "offline", IsTimeout: true}
	}
	controls, err := yoto.NewControls(ctx, yoto.ControlOptions{
		Policy: yoto.DefaultPolicy(), Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler), Transport: transport,
		Wait: func(context.Context, time.Duration) error { return context.Canceled }, Jitter: func(time.Duration) time.Duration { return 0 },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := controls.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	client, err := controls.Client("default")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// A real HTTP exchange on loopback. First the network is down, then it
// recovers. Losing the response after sending the next grant must stop there.
func TestReconnectThenLoseReply(t *testing.T) {
	var requests atomic.Int32
	server := renewalServer(t, &requests)
	defer server.Close()
	now := time.Unix(1800000000, 0)
	client := yoto.NewAPIHTTPClient()
	transport := client.Transport.(*http.Transport)
	transport.Proxy = nil
	dial := transport.DialContext
	var offline atomic.Bool
	offline.Store(true)
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if offline.Load() {
			return nil, errors.New("connection failed")
		}
		return dial(ctx, network, addr)
	}
	defer client.CloseIdleConnections()
	store, opts := vaultFixture(t, nil)
	opts.OAuth = yoto.OAuth{HTTP: client, ClientID: opts.ClientID, LoginBase: server.URL}
	var log bytes.Buffer
	opts.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx := t.Context()
	v, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(ctx, now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Access(ctx, now.Add(time.Minute)); err == nil || errors.Is(err, yoto.ErrSignInRequired) {
		t.Fatal("offline refresh lost sign-in")
	}
	offline.Store(false)
	if token, err := v.Access(ctx, now.Add(90*time.Second)); err != nil || token.AccessToken != "new" {
		t.Fatal("renewal did not resume")
	}
	for range 2 {
		if _, err := v.Access(ctx, now.Add(2*time.Hour)); !errors.Is(err, yoto.ErrSignInRequired) {
			t.Fatal("lost reply must require sign-in")
		}
	}
	state, err := store.Account(ctx)
	if err != nil || state.Status != "needs_sign_in" || requests.Load() != 2 {
		t.Fatal("unexpected replay or account state")
	}
	if !strings.Contains(log.String(), "refresh_unconfirmed") {
		t.Fatal("missing reason")
	}
}

func renewalServer(t *testing.T, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) > 1 {
			if r.FormValue("refresh_token") != "rotated" {
				t.Error("wrong credential after renewal")
			}
			panic(http.ErrAbortHandler)
		}
		if r.FormValue("refresh_token") != "initial-refresh-secret" {
			t.Error("wrong original credential")
		}
		_, _ = w.Write([]byte(`{"access_token":"new","refresh_token":"rotated","expires_in":3600}`))
	}))
}
