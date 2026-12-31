package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kitandbard/internal/daynight"
	"kitandbard/internal/diagnostics"
	"kitandbard/internal/health"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

func TestSystemSupportSummaryAllModesAndZeroPrivateLeakage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		mods    modules.Selection
		wantMod []string
	}{
		{"players-only", modules.Players, []string{"players"}},
		{"studio-only", modules.Studio, []string{"studio"}},
		{"combined", modules.Both, []string{"players", "studio"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newSupportTestServer(t, tc.mods)
			req := httptest.NewRequestWithContext(t.Context(), "GET", "https://home.example/api/v1/system/support", nil)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			w := httptest.NewRecorder()
			srv.Handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
			assertNoPrivateLeakage(t, w.Body.String())
			var summary SupportSummary
			if err := json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
				t.Fatal(err)
			}
			assertSupportSummary(t, summary, tc.mods, tc.wantMod)
		})
	}
}

func newSupportTestServer(t *testing.T, mods modules.Selection) *http.Server {
	t.Helper()
	ctx := t.Context()
	store, err := storage.OpenRuntimeModules(ctx, t.TempDir(), mods)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	var diag *diagnostics.Service
	var events *PlayerEvents
	if mods.Players() {
		diag = makeTestDiagnostics(t, store)
		events = makeTestPlayerEvents(t)
	}
	playersVault, studioVault := makeTestSupportVaults(t, store, mods)
	srv, err := New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      fstest.MapFS{"index.html": {Data: []byte(`<script id="kb-theme"></script><script id="__KB_BOOT__" type="application/json">{}</script>`)}},
		Boot:     Boot{Edition: "community", Version: "0.1.0", Modules: mods.Names(), ModuleVersions: mods.Versions(), SourceURL: "https://github.com/clevermischief/kit-and-bard", License: "AGPL-3.0-only"},
		Security: SecurityOptions{PublicURL: "https://home.example"},
		Accounts: &AccountOptions{
			Modules:      mods,
			AuthMode:     "none",
			Vault:        playersVault,
			StudioVault:  studioVault,
			CheckStorage: store.Check,
			Diagnostics:  diag,
			Health:       fixedHealth{State: health.StateOK},
			Players:      events,
			Now:          time.Now,
			Random:       rand.Reader,
			Support: SupportOptions{
				Version:        "0.1.0",
				License:        "AGPL-3.0-only",
				SourceURL:      "https://github.com/clevermischief/kit-and-bard",
				SchemaVersions: bindTestSchemaVersions(store),
				SevenZip:       true,
				FFmpeg:         mods.Studio(),
				StudioMedia:    mods.Studio(),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func bindTestSchemaVersions(store *storage.Runtime) func(context.Context) (string, []SupportSchemaVersion, error) {
	return func(ctx context.Context) (string, []SupportSchemaVersion, error) {
		layout, raw, err := store.SchemaVersions(ctx)
		if err != nil {
			return layout, nil, err
		}
		out := make([]SupportSchemaVersion, len(raw))
		for i, item := range raw {
			out[i] = SupportSchemaVersion{Store: item.Store, Version: item.Version}
		}
		return layout, out, nil
	}
}

func makeTestSupportVaults(t *testing.T, store *storage.Runtime, mods modules.Selection) (*vault.Vault, *vault.Vault) {
	t.Helper()
	key := make([]byte, 32)
	var playersVault, studioVault *vault.Vault
	var err error
	if mods.Players() {
		playersVault, err = vault.New(t.Context(), vault.Options{
			Repository: store.Account,
			OAuth:      yoto.OAuth{ClientID: "players-client", RedirectURI: "https://home.example/yoto/callback", Scope: yoto.ScopesPlayers},
			Key:        key,
			Random:     rand.Reader,
			ClientID:   "players-client",
			Redirect:   "https://home.example/yoto/callback",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if mods.Studio() {
		studioVault, err = vault.New(t.Context(), vault.Options{
			Repository: store.Account.Grant(storage.GrantStudio),
			OAuth:      yoto.OAuth{ClientID: "studio-client", RedirectURI: "https://home.example/yoto/callback", Scope: yoto.ScopesStudio},
			Key:        key,
			Random:     rand.Reader,
			ClientID:   "studio-client",
			Redirect:   "https://home.example/yoto/callback",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return playersVault, studioVault
}

func makeTestPlayerEvents(t *testing.T) *PlayerEvents {
	t.Helper()
	events, err := NewPlayerEvents("support-test-epoch")
	if err != nil {
		t.Fatal(err)
	}
	events.Publish(PlayerList{
		Status: "ready",
		Players: []PlayerView{
			{
				ID:                  "dev-secret-999",
				Name:                "Bedroom Player",
				Model:               "v3",
				Firmware:            "2.26.4",
				ShellColour:         "orange",
				Connection:          "online",
				MQTTSession:         "connected",
				CardTitle:           "Secret Bedtime Story",
				LastCard:            "Private Family Mix",
				HeadphoneConnection: "wired",
				DayNight:            &daynight.Schedule{},
			},
			{
				ID:          "dev-secret-111",
				Name:        "Kitchen Mini",
				Model:       "mini",
				Firmware:    "2.25.0",
				Connection:  "offline",
				MQTTSession: "disconnected",
			},
		},
	})
	return events
}

func assertNoPrivateLeakage(t *testing.T, rawBody string) {
	t.Helper()
	for _, forbidden := range []string{
		"dev-secret-999",
		"dev-secret-111",
		"Bedroom Player",
		"Kitchen Mini",
		"Secret Bedtime Story",
		"Private Family Mix",
		"orange",
		"203.0.113.42",
		"192.168.1.50",
		"1.1.1.1",
		"api.yotoplay.com",
		"home.example",
		"secret-refresh-token",
		"kb-api-secret",
	} {
		if strings.Contains(rawBody, forbidden) {
			t.Fatalf("support summary leaked private string %q in %s", forbidden, rawBody)
		}
	}
}

func assertSupportSummary(t *testing.T, summary SupportSummary, mods modules.Selection, wantMod []string) {
	t.Helper()
	if summary.Version != "0.1.0" || summary.Edition != "community" || summary.License != "AGPL-3.0-only" {
		t.Fatalf("unexpected identity: %+v", summary)
	}
	if !summary.HTTPS || !summary.Ready || summary.Storage != "ok" || len(summary.Schemas) == 0 || summary.RequestID == "" {
		t.Fatalf("unexpected status/storage: %+v", summary)
	}
	if len(summary.Modules) != len(wantMod) {
		t.Fatalf("modules = %+v, want %v", summary.Modules, wantMod)
	}
	for i, want := range wantMod {
		if summary.Modules[i].Module != want || summary.Modules[i].Version != "0.1.0" {
			t.Fatalf("module[%d] = %+v, want %s 0.1.0", i, summary.Modules[i], want)
		}
	}
	assertSupportPlayers(t, summary, mods)
}

func assertSupportPlayers(t *testing.T, summary SupportSummary, mods modules.Selection) {
	t.Helper()
	if !mods.Players() {
		if len(summary.Players) != 0 {
			t.Fatalf("studio-only should have no players, got %+v", summary.Players)
		}
		return
	}
	if len(summary.Players) != 2 || len(summary.Dependencies) == 0 {
		t.Fatalf("players/deps = %+v / %+v", summary.Players, summary.Dependencies)
	}
	if summary.Players[0].Model != "mini" || summary.Players[0].NightLight || summary.Players[0].Firmware != "2.25.0" {
		t.Fatalf("mini capability = %+v", summary.Players[0])
	}
	if summary.Players[1].Model != "v3" || !summary.Players[1].NightLight || !summary.Players[1].DayNight || !summary.Players[1].Headphones || summary.Players[1].Firmware != "2.26.4" {
		t.Fatalf("v3 capability = %+v", summary.Players[1])
	}
}

func makeTestDiagnostics(t *testing.T, store *storage.Runtime) *diagnostics.Service {
	t.Helper()
	svc, err := diagnostics.New(t.Context(), diagnostics.Options{
		Repository:  store.Players,
		Targets:     []diagnostics.Target{{Kind: "api", Host: "api.yotoplay.com"}},
		Probe:       func(context.Context, diagnostics.Target) string { return "reachable" },
		Address:     func(context.Context) (string, netip.Addr) { return "reachable", netip.MustParseAddr("203.0.113.42") },
		AddressHost: "192.168.1.50",
		Now:         time.Now,
		Jitter:      func(time.Duration) time.Duration { return 0 },
		Logger:      slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Configure(t.Context(), diagnostics.Config{Enabled: true, IntervalMinutes: 15, Resolvers: []string{"1.1.1.1"}, Away: diagnostics.AwayHome}); err != nil {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.Run(runCtx)
	}()
	svc.Request(time.Now())
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(svc.Current().Results) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	return svc
}
