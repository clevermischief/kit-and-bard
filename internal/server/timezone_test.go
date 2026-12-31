package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/modules"
	"kitandbard/internal/zone"
)

type settingsMemory map[string]json.RawMessage

func (m settingsMemory) Setting(_ context.Context, key string) (json.RawMessage, bool, error) {
	raw, ok := m[key]
	return raw, ok, nil
}

func (m settingsMemory) PutSetting(_ context.Context, key string, raw json.RawMessage) error {
	m[key] = raw
	return nil
}

func TestTimezoneRoutesSaveOnlyIANANames(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	household, err := zone.New(t.Context(), settingsMemory{}, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &testLibrary{}, Zone: household}})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "GET", "/api/v1/settings/timezone", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"timezone":"","server":"UTC"`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/settings/timezone", `{"timezone":"Local"}`); w.Code != 400 {
		t.Fatal("Local accepted", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/settings/timezone", `{"timezone":"Europe/London"}`); w.Code != 200 || household.Location().String() != "Europe/London" {
		t.Fatal(w.Code, w.Body)
	}
}
