package notify

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/i18n"
	"kitandbard/internal/vault/credential"
)

type memoryRepo struct {
	mu       sync.Mutex
	rows     map[int64]Stored
	next     int64
	settings map[string]json.RawMessage
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{rows: map[int64]Stored{}, settings: map[string]json.RawMessage{}}
}

func (r *memoryRepo) NotifyChannels(context.Context) ([]Stored, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows := make([]Stored, 0, len(r.rows))
	for _, row := range r.rows {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b Stored) int { return int(a.ID - b.ID) })
	return rows, nil
}

func (r *memoryRepo) NotifyChannel(_ context.Context, id int64) (Stored, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.rows[id]
	if !ok {
		return Stored{}, ErrNotFound
	}
	return row, nil
}

func (r *memoryRepo) CreateNotifyChannel(_ context.Context, row Stored) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	row.ID, row.Revision = r.next, 1
	r.rows[row.ID] = row
	return row.ID, nil
}

func (r *memoryRepo) UpdateNotifyChannel(_ context.Context, row Stored) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.rows[row.ID]
	if !ok {
		return ErrNotFound
	}
	if old.Revision != row.Revision {
		return ErrConflict
	}
	row.Revision, row.LastStatus, row.LastAt = old.Revision+1, old.LastStatus, old.LastAt
	r.rows[row.ID] = row
	return nil
}

func (r *memoryRepo) DeleteNotifyChannel(_ context.Context, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.rows, id)
	return nil
}

func (r *memoryRepo) RecordNotifyDelivery(_ context.Context, id int64, status string, at int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row := r.rows[id]
	row.LastStatus, row.LastAt = status, at
	r.rows[id] = row
	return nil
}

func (r *memoryRepo) Setting(_ context.Context, key string) (json.RawMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	raw, ok := r.settings[key]
	return raw, ok, nil
}

func (r *memoryRepo) PutSetting(_ context.Context, key string, raw json.RawMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settings[key] = raw
	return nil
}

type received struct {
	path, auth string
	body       map[string]any
}

// recorder answers with the queued status codes (then 200) and keeps every request.
type recorder struct {
	mu       sync.Mutex
	codes    []int
	requests []received
}

func (rec *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	rec.mu.Lock()
	rec.requests = append(rec.requests, received{path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body})
	code := http.StatusOK
	if len(rec.codes) > 0 {
		code, rec.codes = rec.codes[0], rec.codes[1:]
	}
	rec.mu.Unlock()
	w.WriteHeader(code)
}

func (rec *recorder) all() []received {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return slices.Clone(rec.requests)
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

func at(hour, minute int) time.Time { return time.Date(2026, 10, 30, hour, minute, 0, 0, time.UTC) }

func newService(t *testing.T, client *http.Client, now *clock) (*Service, *memoryRepo) {
	t.Helper()
	key, err := credential.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	text, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemoryRepo()
	s, err := New(t.Context(), Options{Repository: repo, Client: client, Key: key, Random: rand.Reader, Now: now.Now,
		Logger: slog.New(slog.DiscardHandler), Text: text, RetryDelays: []time.Duration{time.Millisecond, time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	return s, repo
}

func TestEachKindPostsItsOwnFormat(t *testing.T) {
	rec := &recorder{}
	server := httptest.NewServer(rec)
	defer server.Close()
	msg := Message{Event: EventBatteryEvening, Title: "Charge before bed", Body: "Plug in before bed: Mini (18%).", Priority: 5}
	s, _ := newService(t, server.Client(), &clock{now: at(12, 0)})
	for _, kind := range []string{KindNtfy, KindWebhook, KindApprise} {
		if status, _ := s.send(t.Context(), kind, Secret{URL: server.URL + "/alerts/family", Token: "tk"}, msg); status != StatusSent {
			t.Fatalf("%s: %s", kind, status)
		}
	}
	got := rec.all()
	if got[0].path != "/alerts" || got[0].body["topic"] != "family" || got[0].body["message"] != msg.Body || got[0].auth != "Bearer tk" {
		t.Fatalf("ntfy request: %+v", got[0])
	}
	if got[1].path != "/alerts/family" || got[1].body["event"] != EventBatteryEvening || got[1].body["source"] != "kitandbard" {
		t.Fatalf("webhook request: %+v", got[1])
	}
	if got[2].body["type"] != "failure" || got[2].body["body"] != msg.Body {
		t.Fatalf("apprise request: %+v", got[2])
	}
}

func TestStatusCodesDecideRetries(t *testing.T) {
	rec := &recorder{codes: []int{500, 429, 400}}
	server := httptest.NewServer(rec)
	defer server.Close()
	secret := Secret{URL: server.URL + "/hook"}
	s, _ := newService(t, server.Client(), &clock{now: at(12, 0)})
	for _, want := range []struct {
		status string
		retry  bool
	}{{StatusServerError, true}, {"http_429", true}, {StatusRejected, false}, {StatusSent, false}} {
		if status, retry := s.send(t.Context(), KindWebhook, secret, Message{}); status != want.status || retry != want.retry {
			t.Fatalf("got %s %v, want %+v", status, retry, want)
		}
	}
	if status, retry := s.send(t.Context(), KindNtfy, Secret{URL: "ftp://example.test/topic"}, Message{}); status != StatusInvalid || retry {
		t.Fatal("an invalid address was attempted")
	}
}

func TestChannelSecretsStaySealedAndTokensNeverMoveHosts(t *testing.T) {
	s, repo := newService(t, &http.Client{}, &clock{now: at(12, 0)})
	created, err := s.Create(t.Context(), Input{Kind: KindNtfy, Name: " Family ", Enabled: true, Events: []string{EventBatteryEvening},
		URL: "https://ntfy.example.test/private-topic", Token: "secret-token"})
	if err != nil || created.Host != "ntfy.example.test" || !created.HasToken || created.Name != "Family" {
		t.Fatalf("create: %+v %v", created, err)
	}
	raw, _ := json.Marshal(created)
	sealed := repo.rows[created.ID].Sealed
	if strings.Contains(string(raw), "private-topic") || strings.Contains(string(raw), "secret-token") || strings.Contains(string(sealed), "secret-token") {
		t.Fatal("channel address or token is visible")
	}
	assertChannelUpdates(t, s, created)
}

func assertChannelUpdates(t *testing.T, s *Service, created Channel) {
	t.Helper()
	kept, err := s.Update(t.Context(), created.ID, Input{Kind: KindNtfy, Name: "Family", Events: []string{EventSystem}, Revision: created.Revision})
	if err != nil || !kept.HasToken || kept.Enabled || kept.Host != created.Host {
		t.Fatalf("update without address: %+v %v", kept, err)
	}
	moved, err := s.Update(t.Context(), created.ID, Input{Kind: KindNtfy, Name: "Family", URL: "https://other.example.test/topic", Revision: kept.Revision})
	if err != nil || moved.HasToken || moved.Host != "other.example.test" {
		t.Fatalf("a token followed a new address: %+v %v", moved, err)
	}
	if _, err := s.Update(t.Context(), created.ID, Input{Kind: KindWebhook, Name: "Family", Revision: moved.Revision}); err != ErrInvalid {
		t.Fatal("channel kind changed")
	}
	if _, err := s.Update(t.Context(), created.ID, Input{Kind: KindNtfy, Name: "Family", Revision: 1}); err != ErrConflict {
		t.Fatal("stale revision was saved")
	}
}

func TestInputAndSettingsValidation(t *testing.T) {
	for _, in := range []Input{
		{Kind: "email", Name: "x", URL: "https://example.test/x"},
		{Kind: KindNtfy, Name: "x", URL: "https://ntfy.example.test/"},
		{Kind: KindWebhook, Name: "x", URL: "ftp://example.test/x"},
		{Kind: KindWebhook, Name: "", URL: "https://example.test/x"},
		{Kind: KindWebhook, Name: "x", URL: "https://example.test/x", Events: []string{EventSystem, EventSystem}},
		{Kind: KindWebhook, Name: "x", URL: "https://example.test/x", Events: []string{"listening"}},
	} {
		if in.validate(true) == nil {
			t.Fatalf("accepted %+v", in)
		}
	}
	bad := DefaultSettings()
	bad.Battery.Evening = bad.Battery.Morning
	if DefaultSettings().Validate() != nil || bad.Validate() == nil {
		t.Fatal("settings validation")
	}
}

func TestQuietHoursHoldTheLatestAlertAndRetriesRecoverDelivery(t *testing.T) {
	rec := &recorder{codes: []int{503, 503}}
	server := httptest.NewServer(rec)
	defer server.Close()
	now := &clock{now: at(22, 0)}
	s, repo := newService(t, server.Client(), now)
	family, _ := s.Create(t.Context(), Input{Kind: KindWebhook, Name: "Family", Enabled: true, Events: []string{EventSystem}, URL: server.URL + "/family"})
	_, _ = s.Create(t.Context(), Input{Kind: KindWebhook, Name: "Off", Enabled: false, Events: []string{EventSystem}, URL: server.URL + "/off"})
	_, _ = s.Create(t.Context(), Input{Kind: KindWebhook, Name: "Other", Enabled: true, Events: []string{EventBatteryEvening}, URL: server.URL + "/other"})
	down, _ := s.systemMessage("dependency_unreachable")
	up, _ := s.systemMessage("recovered")
	s.dispatch(t.Context(), down)
	s.dispatch(t.Context(), up)
	s.deliveries.Wait()
	if len(rec.all()) != 0 {
		t.Fatal("an alert was sent during quiet hours")
	}
	now.Set(at(7, 1))
	s.Tick(t.Context())
	s.deliveries.Wait()
	got := rec.all()
	if len(got) != 3 || got[2].path != "/family" || got[2].body["message"] != up.Body {
		t.Fatalf("want only the latest held alert, retried twice to one channel: %+v", got)
	}
	if row := repo.rows[family.ID]; row.LastStatus != StatusSent || row.LastAt != at(7, 1).UnixMilli() {
		t.Fatalf("delivery not recorded: %+v", row.Channel)
	}
}

func TestSendTestIgnoresQuietHoursAndRecordsFailure(t *testing.T) {
	rec := &recorder{codes: []int{401}}
	server := httptest.NewServer(rec)
	defer server.Close()
	s, _ := newService(t, server.Client(), &clock{now: at(23, 0)})
	channel, _ := s.Create(t.Context(), Input{Kind: KindApprise, Name: "Apprise", URL: server.URL + "/notify/kb"})
	tested, err := s.Test(t.Context(), channel.ID)
	if err != nil || tested.LastStatus != StatusRejected || len(rec.all()) != 1 {
		t.Fatalf("test alert: %+v %v", tested, err)
	}
}
