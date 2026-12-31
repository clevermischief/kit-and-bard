package server

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type commandFunc func(context.Context, string, actor.ControlRequest) error

func (f commandFunc) Command(ctx context.Context, id string, request actor.ControlRequest) error {
	return f(ctx, id, request)
}

func commandFixture(t *testing.T, mode string, commander PlayerCommander) (*accountFixture, *PlayerEvents) {
	t.Helper()
	return editedCommandFixture(t, mode, commander, nil)
}

// editedCommandFixture lets a test set more account options before the server is built.
func editedCommandFixture(t *testing.T, mode string, commander PlayerCommander, edit func(*AccountOptions)) (*accountFixture, *PlayerEvents) {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	events := testEvents(t)
	var err error
	accounts := &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Commands: commander}
	if edit != nil {
		edit(accounts)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: accounts})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "invented", Connection: "online", Playback: "playing", ControlRevision: strings.Repeat("a", 64)}}})
	return f, events
}

func controlBody(action string) string {
	return `{"action":"` + action + `","control_revision":"` + strings.Repeat("a", 64) + `"}`
}

func TestCommandAPIReportsHandoffOnlyAndRedactsFailures(t *testing.T) {
	var calls atomic.Int32
	var result error
	f, events := commandFixture(t, "none", commandFunc(func(ctx context.Context, id string, request actor.ControlRequest) error {
		calls.Add(1)
		if id != "invented" || request.Action != "pause" {
			t.Error("wrong command target")
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 5*time.Second {
			t.Error("command context is unbounded")
		}
		return result
	}))
	w := f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause"))
	if w.Code != 202 || strings.TrimSpace(w.Body.String()) != `{"status":"sent"}` || events.Current().Players[0].Playback != "playing" {
		t.Fatal("broker receipt claimed player completion")
	}
	for _, sample := range []struct {
		err  error
		code int
	}{
		{actor.ErrControlChanged, 409}, {actor.ErrControlBusy, 409}, {actor.ErrControlUnavailable, 409},
		{actor.ErrControlUncertain, 503}, {errors.New("private-broker-token"), 503},
	} {
		result = sample.err
		w = f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause"))
		if w.Code != sample.code || strings.Contains(w.Body.String(), "private-broker-token") {
			t.Fatal("command error was misreported or leaked transport details")
		}
	}
	if calls.Load() != 6 || f.calls.Load() != 0 {
		t.Fatal("command was retried or contacted account endpoints")
	}
}

func TestCommandValidationAndVisibilityNeverDispatchInvalidRequests(t *testing.T) {
	var calls atomic.Int32
	f, events := commandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { calls.Add(1); return nil }))
	for _, body := range []string{`{}`, controlBody("card/start"), `{"action":"pause"}`, `{"action":"volume_up","control_revision":"` + strings.Repeat("a", 64) + `","volume":100}`,
		`{"action":"volume_set","control_revision":"` + strings.Repeat("a", 64) + `"}`,
		`{"action":"volume_set","control_revision":"` + strings.Repeat("a", 64) + `","level":17}`,
		`{"action":"volume_up","control_revision":"` + strings.Repeat("a", 64) + `","level":3}`} {
		if w := f.request(t, "POST", "/api/v1/players/invented/commands", body); w.Code != 400 {
			t.Fatal("invalid command admitted")
		}
	}
	if w := f.request(t, "POST", "/api/v1/players/sample-reading/commands", controlBody("pause")); w.Code != 404 {
		t.Fatal("sample ID accepted")
	}
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{}})
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause")); w.Code != 404 {
		t.Fatal("hidden player accepted")
	}
	if calls.Load() != 0 {
		t.Fatal("invalid command reached dispatcher")
	}
}

func TestCommandEndpointKeepsNoLoginRequestAndAdministratorGuards(t *testing.T) {
	var calls atomic.Int32
	commander := commandFunc(func(context.Context, string, actor.ControlRequest) error { calls.Add(1); return nil })
	f, _ := commandFixture(t, "none", commander)
	for _, sample := range []struct {
		origin, content, fetch string
		code                   int
	}{
		{"http://attacker.invalid", "application/json", "", 403},
		{"http://example.com", "text/plain", "same-origin", 415},
		{"http://example.com", "application/json", "cross-site", 403},
		{"", "application/json", "", 403}, // a script, even with the old opt-in header
	} {
		req := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/players/invented/commands", strings.NewReader(controlBody("pause")))
		req.Header.Set("Origin", sample.origin)
		req.Header.Set("Content-Type", sample.content)
		req.Header.Set("Sec-Fetch-Site", sample.fetch)
		req.Header.Set("X-KitAndBard-CSRF", "1")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, req)
		if w.Code != sample.code {
			t.Fatal("no-login request guard bypassed")
		}
	}
	f, _ = commandFixture(t, "admin", commander)
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause")); w.Code != http.StatusUnauthorized {
		t.Fatal("command bypassed administrator login")
	}
	if calls.Load() != 0 {
		t.Fatal("rejected request reached dispatcher")
	}
}

// The tile's volume picker sends an exact step, with the same revision guard.
func TestExactVolumeReachesThePlayer(t *testing.T) {
	var got actor.ControlRequest
	f, _ := commandFixture(t, "none", commandFunc(func(_ context.Context, _ string, request actor.ControlRequest) error { got = request; return nil }))
	body := `{"action":"volume_set","control_revision":"` + strings.Repeat("a", 64) + `","level":6}`
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", body); w.Code != 202 || got.Level == nil || *got.Level != 6 || got.Revision != strings.Repeat("a", 64) {
		t.Fatal(w.Code, got)
	}
}
