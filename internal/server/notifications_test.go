package server

import (
	"context"
	"crypto/rand"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/modules"
	"kitandbard/internal/notify"
)

type notificationsFake struct {
	settings notify.Settings
	channels []notify.Channel
	tested   int64
}

func (f *notificationsFake) Settings() notify.Settings { return f.settings }
func (f *notificationsFake) Configure(_ context.Context, s notify.Settings) (notify.Settings, error) {
	if err := s.Validate(); err != nil {
		return notify.Settings{}, err
	}
	f.settings = s
	return s, nil
}
func (f *notificationsFake) Channels(context.Context) ([]notify.Channel, error) {
	return f.channels, nil
}
func (f *notificationsFake) Create(_ context.Context, in notify.Input) (notify.Channel, error) {
	if len(f.channels) >= 1 {
		return notify.Channel{}, notify.ErrTooMany
	}
	channel := notify.Channel{ID: 1, Kind: in.Kind, Name: in.Name, Host: "ntfy.example.test", Revision: 1}
	f.channels = append(f.channels, channel)
	return channel, nil
}
func (f *notificationsFake) Update(_ context.Context, id int64, in notify.Input) (notify.Channel, error) {
	if id != 1 {
		return notify.Channel{}, notify.ErrNotFound
	}
	if in.Revision != 1 {
		return notify.Channel{}, notify.ErrConflict
	}
	return f.channels[0], nil
}
func (f *notificationsFake) Delete(_ context.Context, id int64) error {
	if id != 1 {
		return notify.ErrNotFound
	}
	f.channels = nil
	return nil
}
func (f *notificationsFake) Test(_ context.Context, id int64) (notify.Channel, error) {
	f.tested = id
	channel := f.channels[0]
	channel.LastStatus = notify.StatusSent
	return channel, nil
}

func (f *notificationsFake) PushKey() string { return "BPushKey" }

func TestNotificationEndpointsMapErrorsAndNeverEchoSecrets(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	alerts := &notificationsFake{settings: notify.DefaultSettings()}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &testLibrary{}, Notifications: alerts}})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "GET", "/api/v1/notifications", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"events":["battery_level","battery_evening","battery_morning","system","routine_stream","review_ready"],"push_key":"BPushKey"`) {
		t.Fatalf("view = %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/notifications/settings", `{"quiet_start":22,"quiet_end":7,"battery":{"enabled":true,"threshold":2,"evening":1140,"morning":420}}`); w.Code != 400 {
		t.Fatal("invalid threshold accepted")
	}
	create := `{"kind":"ntfy","name":"Family","enabled":true,"events":["system"],"url":"https://ntfy.example.test/private-topic","token":"secret-token","clear_token":false,"revision":0}`
	w := f.request(t, "POST", "/api/v1/notifications/channels", create)
	if w.Code != 201 || strings.Contains(w.Body.String(), "private-topic") || strings.Contains(w.Body.String(), "secret-token") {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	for _, check := range []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/api/v1/notifications/channels", create, 409},
		{"PUT", "/api/v1/notifications/channels/2", `{"kind":"ntfy","name":"x","revision":1}`, 404},
		{"PUT", "/api/v1/notifications/channels/1", `{"kind":"ntfy","name":"x","revision":4}`, 409},
		{"PUT", "/api/v1/notifications/channels/zero", `{"kind":"ntfy","name":"x","revision":1}`, 404},
		{"POST", "/api/v1/notifications/channels/1/test", ``, 200},
		{"DELETE", "/api/v1/notifications/channels/3", ``, 404},
		{"DELETE", "/api/v1/notifications/channels/1", ``, 204},
	} {
		if w := f.request(t, check.method, check.path, check.body); w.Code != check.code {
			t.Fatalf("%s %s = %d %s", check.method, check.path, w.Code, w.Body)
		}
	}
	if alerts.tested != 1 {
		t.Fatal("test alert not sent to the requested channel")
	}
}
