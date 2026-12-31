package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/modules"
)

func exportFixture(t *testing.T, mode string, source instanceexport.Source) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	if source == nil {
		source = f.store
	}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Exports: instanceexport.New(source, time.Now, "test")}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestInstanceExportAPISelectionAndDownload(t *testing.T) {
	f := exportFixture(t, "none", nil)
	w := f.request(t, "GET", "/api/v1/instance/export", "")
	var catalog instanceexport.ExportCatalog
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &catalog) != nil || len(catalog.Sections) != 15 {
		t.Fatal(w.Code, w.Body)
	}
	if err := f.store.PutHistoryRetention(t.Context(), 30); err != nil {
		t.Fatal(err)
	}
	w = f.request(t, "POST", "/api/v1/instance/export", `{"scope":"settings","sections":["players.settings"]}`)
	var bundle instanceexport.Bundle
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &bundle) != nil {
		t.Fatal(w.Code, w.Body)
	}
	if len(bundle.Sections) != 1 || string(bundle.Sections["players.settings"]) != `[{"history_retention_days":30}]` {
		t.Fatal(bundle)
	}
	if w.Header().Get("Content-Disposition") != `attachment; filename="kit-and-bard-instance-export.json"` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Header())
	}
	for _, body := range []string{`{}`, `{"scope":"data","sections":[]}`, `{"scope":"data","sections":["players.settings"]}`, `{"scope":"combined","sections":["studio.projects"]}`, `{"scope":"combined","sections":["players.history","players.history"]}`, `{"scope":"data","sections":["players.history"],"unknown":true}`} {
		if w := f.request(t, "POST", "/api/v1/instance/export", body); w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("export contacted provider")
	}
}

type failingExport struct{ err error }

func (s failingExport) ExportSnapshot(context.Context, []string, func() time.Time) (instanceexport.Snapshot, error) {
	return instanceexport.Snapshot{}, s.err
}

func TestInstanceExportAPIFailuresAreBoundedAndRedacted(t *testing.T) {
	for _, item := range []struct {
		err    error
		status int
	}{
		{instanceexport.ErrTooLarge, 413}, {instanceexport.ErrBusy, 429}, {context.Canceled, 503}, {errors.New("https://private.example?token=secret"), 503},
	} {
		f := exportFixture(t, "none", failingExport{item.err})
		w := f.request(t, "POST", "/api/v1/instance/export", `{"scope":"data","sections":["players.history"]}`)
		if w.Code != item.status || strings.Contains(w.Body.String(), "token") || w.Header().Get("Content-Disposition") != "" {
			t.Fatal(w.Code, w.Body)
		}
	}
}

func TestInstanceExportAPIRetainsAuthenticationAndRequestGuards(t *testing.T) {
	f := exportFixture(t, "admin", nil)
	for _, method := range []string{"GET", "POST"} {
		body := ""
		if method == "POST" {
			body = "{}"
		}
		if w := f.request(t, method, "/api/v1/instance/export", body); w.Code != 401 {
			t.Fatal(method, w.Code)
		}
	}
	f = exportFixture(t, "none", nil)
	for _, item := range []struct {
		host, origin, site, kind string
		status                   int
	}{
		{"malicious.test", "http://example.com", "same-origin", "application/json", 421},
		{"example.com", "http://malicious.test", "same-origin", "application/json", 403},
		{"example.com", "http://example.com", "cross-site", "application/json", 403},
		{"example.com", "http://example.com", "same-origin", "text/plain", 415},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://"+item.host+"/api/v1/instance/export", strings.NewReader("{}"))
		r.Header.Set("Origin", item.origin)
		r.Header.Set("Sec-Fetch-Site", item.site)
		r.Header.Set("Content-Type", item.kind)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != item.status {
			t.Fatal(item, w.Code)
		}
	}
}

func (s failingExport) ExportCatalog() instanceexport.ExportCatalog { return instanceexport.Catalog() }

func TestInstanceExportAPICatalogAndValidationFollowSource(t *testing.T) {
	base := exportFixture(t, "none", nil)
	f := exportFixture(t, "none", base.store.LibraryExports())
	w := f.request(t, "GET", "/api/v1/instance/export", "")
	var catalog instanceexport.ExportCatalog
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &catalog) != nil || len(catalog.Sections) != 2 || len(catalog.EnabledModules) != 1 || catalog.EnabledModules[0] != "shared" {
		t.Fatal("API advertised disabled Players exports", w.Code, w.Body)
	}
	w = f.request(t, "POST", "/api/v1/instance/export", `{"scope":"settings","sections":["players.remember_settings"]}`)
	if w.Code != 400 {
		t.Fatal("unavailable section reached storage", w.Code)
	}
	w = f.request(t, "POST", "/api/v1/instance/export", `{"scope":"data","sections":["shared.library"]}`)
	var bundle instanceexport.Bundle
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &bundle) != nil || len(bundle.Manifest.Sections) != 2 || len(bundle.Manifest.OwnerSnapshots) != 1 {
		t.Fatal("API lost source boundaries", w.Code, w.Body)
	}
}
