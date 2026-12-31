package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/diagnostics"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

// Both runtime grants must consult the diagnostics worker even though it is
// composed after the vaults. Any attempted network operation fails this test.
func TestBothGrantsObserveOfflineDiagnostics(t *testing.T) {
	stores, cfg := persistenceFixture(t, false)
	network := &rejectRuntimeNetwork{}
	cfg.oauth.HTTP = &http.Client{Transport: network, Timeout: time.Second}
	cfg.studioOAuth.HTTP = cfg.oauth.HTTP
	logger := slog.New(slog.DiscardHandler)
	accounts, err := makeAccounts(t.Context(), bindAccountStores(stores), cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	synctest.Test(t, func(t *testing.T) {
		worker, err := diagnostics.New(t.Context(), diagnostics.Options{
			Repository: bindPlayerStores(stores).diagnostics,
			Now:        func() time.Time { return now }, Jitter: func(time.Duration) time.Duration { return 0 }, Logger: logger,
			Targets: []diagnostics.Target{{Kind: "authentication", Host: "login.invalid"}},
			Probe:   func(context.Context, diagnostics.Target) string { return "dns_failed" },
		})
		if err != nil {
			t.Fatal(err)
		}
		accounts.Diagnostics = worker
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		worker.Request(now)
		go worker.Run(ctx)
		synctest.Wait()
	})
	for _, grant := range []*vault.Vault{accounts.Vault, accounts.StudioVault} {
		if err := grant.Put(t.Context(), now, yoto.Token{AccessToken: "access", RefreshToken: "refresh", Expiry: now.Add(time.Minute)}); err != nil {
			t.Fatal(err)
		}
		if _, err := grant.Access(t.Context(), now.Add(time.Minute)); !errors.Is(err, yoto.ErrCircuitOpen) {
			t.Fatal("missing outage pause")
		}
		if status, err := grant.Status(t.Context()); err != nil || status != "ok" {
			t.Fatal("outage invalidated sign-in")
		}
	}
	if network.calls.Load() != 0 {
		t.Fatal("attempted renewal during outage")
	}
}
