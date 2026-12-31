package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"

	"kitandbard/internal/modules"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/yoto"
)

// Studio-only signs in with its own app, so it reads the provider settings and
// holds the Studio grant, but never reads Players settings or constructs player work.
func TestStudioStartupHoldsOnlyItsGrantAndConstructsNoPlayerWork(t *testing.T) {
	root := t.TempDir()
	getenv := studioEnvironment
	cfg, err := readConfig(t.Context(), getenv, root)
	if err != nil {
		t.Fatal(err)
	}
	stores, err := storage.OpenRuntimeModules(t.Context(), root, cfg.modules)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stores.Close(context.Background()) }()
	f, err := composeFeatures(t.Context(), stores, cfg, compositionOptions{getenv: getenv, dataDir: root, logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	defer f.close(slog.New(slog.DiscardHandler))
	if f.accounts.Vault != nil || f.accounts.StudioVault == nil || f.events != nil || f.players.pool != nil || f.players.persistence != nil || f.players.diagnostics != nil || f.players.library != nil {
		t.Fatal("Studio constructed Players runtime or lacks its grant")
	}
	if cfg.studioOAuth.ClientID != "studio-client" || cfg.studioOAuth.Scope != yoto.ScopesStudio {
		t.Fatal("Studio app configuration", cfg.studioOAuth.ClientID, cfg.studioOAuth.Scope)
	}
	var workers, writers sync.WaitGroup
	f.players.startWorkers(t.Context(), t.Context(), &workers, &writers)
	workers.Wait()
	writers.Wait()
	f.players.flush(t.Context(), slog.New(slog.DiscardHandler))
	app := studioServerFixture(t, f.accounts, cfg)
	assertStudioRoutes(t, app)
	// Studio keeps covers and icons for its card library in the shared artwork cache.
	for _, name := range []string{"players.db", "config-snapshots", "tenants", "catalog.db"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("disabled artifact created", name, err)
		}
	}
}

func studioEnvironment(name string) string {
	switch name {
	case "APP_MODULES":
		return "studio"
	case "PUBLIC_HOSTS":
		return "localhost"
	case "YOTO_STUDIO_CLIENT_ID":
		return "studio-client"
	case "HISTORY_RETENTION_DAYS":
		panic("Studio read Players configuration")
	default:
		return ""
	}
}

func studioServerFixture(t *testing.T, accounts *server.AccountOptions, cfg appConfig) *http.Server {
	t.Helper()
	app, err := server.New(server.Options{Logger: slog.New(slog.DiscardHandler), Accounts: accounts, Security: cfg.security,
		Web: fstest.MapFS{"index.html": {Data: []byte(`<html><script id="kb-theme">void 0</script><script id="__KB_BOOT__" type="application/json">{}</script></html>`)}}, Boot: server.Boot{Edition: "community", Version: "modules-test"}})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func assertStudioRoutes(t *testing.T, app *http.Server) {
	t.Helper()
	for _, path := range []string{"/readyz", "/api/v1/setup/status", "/api/v1/auth/me", "/api/v1/system/status", "/api/v1/studio", "/api/v1/instance/export", "/api/v1/services"} {
		reply := runtimeRequest(t, app, http.MethodGet, path, "")
		if reply.Code != 200 {
			t.Fatal(path, reply.Code, reply.Body.String())
		}
	}
	for _, path := range []string{"/api/v1/players", "/api/v1/players/preferences", "/api/v1/events", "/api/v1/history", "/api/v1/battery/settings", "/api/v1/library", "/api/v1/system/diagnostics", "/api/v1/cards/A/bookmark"} {
		reply := runtimeRequest(t, app, http.MethodGet, path, "")
		if reply.Code != 404 {
			t.Fatal("disabled route registered", path, reply.Code)
		}
	}
	reply := runtimeRequest(t, app, http.MethodPost, "/api/v1/yoto/connect", `{"app":"players"}`)
	if reply.Code != 400 {
		t.Fatal("disabled Players sign-in offered", reply.Code)
	}
	if reply = runtimeRequest(t, app, http.MethodPost, "/api/v1/yoto/connect", `{"app":"studio"}`); reply.Code != 200 {
		t.Fatal("Studio sign-in unavailable", reply.Code, reply.Body.String())
	}
	reply = runtimeRequest(t, app, http.MethodPost, "/api/v1/instance/export", `{"scope":"data","sections":["players.history"]}`)
	if reply.Code != 400 {
		t.Fatal("unavailable owner export accepted", reply.Code)
	}
	var status server.SystemStatus
	reply = runtimeRequest(t, app, http.MethodGet, "/api/v1/system/status", "")
	if err := json.Unmarshal(reply.Body.Bytes(), &status); err != nil || !status.Ready || status.Account != "not_required" || status.StudioAccount != "not_linked" {
		t.Fatal("Studio requires Players readiness or a linked grant", status, err)
	}
}

func TestPlayersOnlyOmitsStudioRoute(t *testing.T) {
	stores, cfg := persistenceFixture(t, false)
	cfg.modules = modules.Players
	f, err := composeFeatures(t.Context(), stores, cfg, compositionOptions{getenv: func(string) string { return "" }, dataDir: filepath.Dir(cfg.keyPath), logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	defer f.close(slog.New(slog.DiscardHandler))
	app := studioServerFixture(t, f.accounts, cfg)
	if reply := runtimeRequest(t, app, http.MethodGet, "/api/v1/studio", ""); reply.Code != 404 {
		t.Fatal("Players-only registered Studio", reply.Code)
	}
	if reply := runtimeRequest(t, app, http.MethodGet, "/api/v1/services", ""); reply.Code != 404 {
		t.Fatal("Players-only registered connected services", reply.Code)
	}
	if f.accounts.Studio != nil || f.accounts.Services != nil {
		t.Fatal("Players-only constructed Studio sources")
	}
}
