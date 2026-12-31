package server

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/services"
	"kitandbard/internal/sessionwatch"
)

// fakeSessions answers every command with one result and keeps what it was sent.
type fakeSessions struct {
	mu      sync.Mutex
	sent    []services.Command
	sources []commandlog.CommandSource
	speeds  services.Speeds
	err     error
}

func (f *fakeSessions) Command(ctx context.Context, player string, in services.Command) (services.Speeds, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if player != "invented" {
		return services.Speeds{}, errors.New("wrong player")
	}
	f.sent, f.sources = append(f.sent, in), append(f.sources, commandlog.SourceFrom(ctx))
	return f.speeds, f.err
}

func sessionFixture(t *testing.T) (*accountFixture, *fakeSessions, *memoryCommands) {
	t.Helper()
	sessions, store := &fakeSessions{}, &memoryCommands{}
	log, err := commandlog.New(store, time.Now, func(string) string { return "Invented" })
	if err != nil {
		t.Fatal(err)
	}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.SessionControls, o.CommandLog = sessions, log
	})
	return f, sessions, store
}

func TestASessionCommandReachesThePlayersSessionAndIsLogged(t *testing.T) {
	f, sessions, store := sessionFixture(t)
	if w := f.request(t, "POST", "/api/v1/players/invented/session/skip", `{"seconds":-30}`); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"done"}` {
		t.Fatal(w.Code, w.Body)
	}
	sessions.speeds = services.Speeds{Rate: 1.5, Min: 0.5, Max: 2}
	if w := f.request(t, "POST", "/api/v1/players/invented/session/rate", `{"rate":1.5}`); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"done","rate":1.5}` {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/players/invented/session/next", `{}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	checkSent(t, sessions)
	entries := store.list()
	if len(entries) != 3 || entries[0].Action != "session_skip" || *entries[0].Detail.Seconds != -30 || *entries[1].Detail.Rate != 1.5 || entries[2].Result != "sent" {
		t.Fatalf("logged %+v", entries)
	}
}

func checkSent(t *testing.T, sessions *fakeSessions) {
	t.Helper()
	if len(sessions.sent) != 3 || sessions.sent[0] != (services.Command{Name: "skip", Seconds: -30}) || sessions.sent[1].Rate != 1.5 || sessions.sent[2].Name != "next" {
		t.Fatalf("sent %+v", sessions.sent)
	}
	if source := sessions.sources[0]; source.Kind != commandlog.KindWeb || source.Via != "player_controls" {
		t.Fatalf("source %+v", source)
	}
}

func TestASessionCommandTheContractDoesNotTakeIsNeverSent(t *testing.T) {
	f, sessions, _ := sessionFixture(t)
	for _, c := range []struct{ control, body string }{
		{"skip", `{}`}, {"skip", `{"seconds":45}`}, {"skip", `{"seconds":30,"rate":1}`}, {"rate", `{}`}, {"rate", `{"rate":0}`},
		{"rate", `{"rate":9}`}, {"pause", `{"seconds":30}`}, {"seek", `{}`}, {"next", `{"key":"x"}`},
	} {
		if w := f.request(t, "POST", "/api/v1/players/invented/session/"+c.control, c.body); w.Code != 400 {
			t.Fatalf("%s %s: %d", c.control, c.body, w.Code)
		}
	}
	if w := f.request(t, "POST", "/api/v1/players/hidden/session/pause", `{}`); w.Code != 404 {
		t.Fatal("a player not on the page was sent a command", w.Code)
	}
	if len(sessions.sent) != 0 {
		t.Fatalf("sent %+v", sessions.sent)
	}
}

func TestASessionCommandsRefusalIsSaidPlainly(t *testing.T) {
	f, sessions, store := sessionFixture(t)
	for _, c := range []struct {
		err  error
		code int
		says string
	}{
		{sessionwatch.ErrNotOffered, 409, "session_control_not_offered"},
		{services.Failure{Code: services.FailNotOffered}, 409, "session_control_not_offered"},
		{services.Failure{Code: services.FailUnsupported}, 422, "session_control_unsupported"},
		{services.Failure{Code: services.FailGrant}, 409, "session_controls_not_allowed"},
		{services.Failure{Code: services.FailUnavailable}, 503, "session_control_unavailable"},
		{errors.New("http://10.0.0.5/s/secret"), 503, "session_control_unavailable"},
	} {
		sessions.err = c.err
		w := f.request(t, "POST", "/api/v1/players/invented/session/pause", `{}`)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.says) || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%v: %d %s", c.err, w.Code, w.Body)
		}
	}
	if entries := store.list(); entries[0].Result != "not_offered" || entries[2].Result != "unsupported" || entries[5].Result != "failed" {
		t.Fatalf("logged %+v", entries)
	}
}
