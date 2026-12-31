package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/hardware"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

// hidden names players hidden from the Players page whose settings stay reachable.
func hardwareFixture(t *testing.T, mode string, hidden ...string) (*accountFixture, *PlayerEvents, *int) {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	events := testEvents(t)
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "p", Name: "Fixture shelf"}}})
	cfg := yoto.DeviceConfig{"maxVolumeLimit": json.RawMessage(`"16"`), "alarms": json.RawMessage(`[]`), "future": json.RawMessage(`"private-unknown"`)}
	configs := map[string]yoto.DeviceConfig{"p": cfg, "q": maps.Clone(cfg)}
	records := make(map[string]hardware.UndoRecord)
	writes := 0
	allowed := func(id string) bool { return visiblePlayer(events.Current(), id) || slices.Contains(hidden, id) }
	source, err := hardware.New(hardware.Options{Epoch: "fixture", Now: time.Now, Allowed: allowed, AccountVersion: f.vault.AuthorizationVersion,
		Read: func(ctx context.Context, id string) (yoto.DeviceConfig, error) {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > 25*time.Second {
				t.Error("unbounded request")
			}
			return maps.Clone(configs[id]), ctx.Err()
		},
		Write: func(_ context.Context, id string, next yoto.DeviceConfig, _ uint64, _ func() bool) error {
			writes++
			configs[id] = maps.Clone(next)
			return nil
		},
		Snapshot: func(context.Context, string, time.Time, yoto.DeviceConfig) error { return nil },
		ReadUndo: func(_ context.Context, id string) (hardware.UndoRecord, error) { return records[id], nil },
		SaveUndo: func(_ context.Context, id string, r hardware.UndoRecord) error { records[id] = r; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Players: events, Hardware: source, SettingsAllowed: allowed}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.vault.Put(t.Context(), time.Now(), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return f, events, &writes
}

func TestHardwareRoutesPreserveConfigAndRejectReplayHiddenAndInvalid(t *testing.T) {
	f, events, writes := hardwareFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/players/p/hardware", "")
	var view hardware.HardwareView
	checkHardwareRead(t, w, &view)
	if *writes != 0 {
		t.Fatal("read mutated player")
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable settings")
	}
	body := `{"revision":"` + view.Revision + `","action":"volume","day_max":8}`
	w = f.request(t, "PUT", "/api/v1/players/p/hardware", body)
	if w.Code != 200 || *writes != 1 {
		t.Fatal("save failed")
	}
	if w := f.request(t, "PUT", "/api/v1/players/p/hardware", body); w.Code != 409 || *writes != 1 {
		t.Fatal("mutation replayed")
	}
	if w := f.request(t, "PUT", "/api/v1/players/p/hardware", `{"revision":"x","action":"volume","unknown":"private"}`); w.Code != 400 {
		t.Fatal("unknown field accepted")
	}
	events.Replace(PlayerList{Status: "ready", Players: []PlayerView{}})
	if w := f.request(t, "GET", "/api/v1/players/p/hardware", ""); w.Code != 404 {
		t.Fatal("hidden player leaked")
	}
	if w := f.request(t, "PUT", "/api/v1/players/p/hardware", body); w.Code != 404 || *writes != 1 {
		t.Fatal("hidden player mutated")
	}
}

func checkHardwareRead(t *testing.T, w *httptest.ResponseRecorder, view *hardware.HardwareView) {
	t.Helper()
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), view) != nil || view.DayMax == nil || *view.DayMax != 16 || view.NightMax != nil || strings.Contains(w.Body.String(), "private-unknown") {
		t.Fatal("invalid/leaky read")
	}
}

func TestHardwareRoutesRetainAdminAndNoLoginRequestProtections(t *testing.T) {
	f, _, _ := hardwareFixture(t, "admin")
	if w := f.request(t, "GET", "/api/v1/players/p/hardware", ""); w.Code != 401 {
		t.Fatal("GET auth bypass")
	}
	if w := f.request(t, "PUT", "/api/v1/players/p/hardware", `{}`); w.Code != 401 {
		t.Fatal("PUT auth bypass")
	}
	f, _, _ = hardwareFixture(t, "none")
	for _, tc := range []struct {
		origin, host, content, site string
		status                      int
	}{
		{"http://attacker.test", "example.com", "application/json", "same-origin", 403},
		{"http://example.com", "attacker.test", "application/json", "same-origin", 421},
		{"http://example.com", "example.com", "text/plain", "same-origin", 415},
		{"http://example.com", "example.com", "application/json", "cross-site", 403},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "PUT", "http://example.com/api/v1/players/p/hardware", strings.NewReader(`{}`))
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.content)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("guard: %d want %d", w.Code, tc.status)
		}
	}
}

func TestHardwareErrorsNeverExposeUpstreamBodiesOrSnapshotPaths(t *testing.T) {
	for _, err := range []error{errors.New("private/path/token-secret"), hardware.ErrConflict, hardware.ErrUncertain, yoto.ErrScopeMissing, yoto.ErrSignInRequired} {
		w := httptest.NewRecorder()
		hardwareError(w, err)
		if strings.Contains(w.Body.String(), "private/") || strings.Contains(w.Body.String(), "token-secret") {
			t.Fatal("error leaked details")
		}
	}
}

// A player hidden from the Players page still opens its own settings on its page; an
// unknown one does not, and it is not offered as a copy destination.
func TestHiddenPlayerSettingsStayReachable(t *testing.T) {
	f, _, _ := hardwareFixture(t, "none", "q")
	w := f.request(t, "GET", "/api/v1/players/q/hardware", "")
	var view hardware.HardwareView
	checkHardwareRead(t, w, &view)
	if w := f.request(t, "GET", "/api/v1/players/z/hardware", ""); w.Code != 404 {
		t.Fatal("unknown player's settings read", w.Code)
	}
	body := `{"revision":"x","indices":[0],"target_id":"q"}`
	if w := f.request(t, "POST", "/api/v1/players/p/alarms/copy/preview", body); w.Code != 404 {
		t.Fatal("hidden player accepted as a copy destination", w.Code)
	}
}
