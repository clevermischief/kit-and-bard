package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/vault/credential"
)

func connectionAnswer(body string) *httptest.Server {
	return httptest.NewServer(answer("application/json", []byte(body)))
}

func TestConnectSavesOnlyAMediaCatalogMajorOne(t *testing.T) {
	for name, test := range map[string]struct {
		body string
		want string
	}{
		"another format":     {`{"format":"something-else","version":1,"name":"X","profiles":[{"id":"media-catalog","major":1}]}`, FailFormat},
		"no format":          {`{"version":1,"profiles":[{"id":"media-catalog","major":1}]}`, FailFormat},
		"version two":        {`{"format":"media-connection","version":2,"name":"X","profiles":[{"id":"media-catalog","major":1}]}`, FailFormat},
		"no profiles":        {`{"format":"media-connection","version":1,"name":"X","profiles":[]}`, FailProfile},
		"another profile":    {`{"format":"media-connection","version":1,"name":"X","profiles":[{"id":"speaker-controller","major":1}]}`, FailProfile},
		"catalog major two":  {`{"format":"media-connection","version":1,"name":"X","profiles":[{"id":"media-catalog","major":2}]}`, FailProfile},
		"not a json object":  {`[1,2,3]`, FailAnswer},
		"version as a word":  {`{"format":"media-connection","version":"1","profiles":[{"id":"media-catalog","major":1}]}`, FailAnswer},
		"catalog among more": {`{"format":"media-connection","version":1,"name":"X","later":true,"profiles":[{"id":"other","major":3},{"id":"media-catalog","major":1,"features":["covers"],"new":1}]}`, ""},
	} {
		f, server := newFixture(t), connectionAnswer(test.body)
		connection, err := f.Connect(t.Context(), Input{Address: server.URL, Key: standInKey})
		server.Close()
		rows, _ := f.repo.ConnectedServices(t.Context())
		if test.want == "" {
			if err != nil || len(rows) != 1 || connection.Name != "X" || !slices.Equal(connection.Features, []string{"covers"}) {
				t.Errorf("%s: %+v %v", name, connection, err)
			}
			continue
		}
		if !failed(err, test.want) || len(rows) != 0 {
			t.Errorf("%s: %v, %d saved", name, err, len(rows))
		}
	}
}

func TestConnectValidatesBeforeItCalls(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	for _, in := range []Input{
		{Address: s.base(), Key: ""}, {Address: s.base(), Key: "two words"}, {Address: s.base(), Key: "line\r\nInjected: 1"},
		{Address: s.base(), Key: strings.Repeat("k", 513)}, {Address: s.base(), Key: "clé"}, {Address: s.base() + "?x=1", Key: standInKey},
		{Address: "ftp://audio.example", Key: standInKey}, {Address: s.base(), Key: standInKey, Name: strings.Repeat("n", 61)},
	} {
		if _, err := f.Connect(t.Context(), in); err != ErrInvalid {
			t.Errorf("accepted %q: %v", in.Address, err)
		}
	}
	if len(s.requests()) != 0 {
		t.Fatal("an invalid connection was tried", s.requests())
	}
}

func TestConnectNamesTheConnectionAndHidesItsAddressAndKey(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	same(t, "connect", nil, connection, Connection{ID: 1, Name: "Household audio", Host: strings.TrimPrefix(s.URL, "http://"),
		Features: []string{"covers", "listeners", "source-icons"}, Grants: []string{"catalog"}, HasKey: true, LastStatus: StatusOK, LastAt: 1800000000000, LastOKAt: 1800000000000})
	named, err := f.Connect(t.Context(), Input{Address: s.base(), Key: standInKey, Name: "  Kitchen shelf  "})
	same(t, "the parent's name", err, named.Name, "Kitchen shelf")
	// What is kept and what is shown never holds the key or the path of the address.
	row, _ := f.repo.ConnectedService(t.Context(), 1)
	shown, _ := json.Marshal(connection)
	kept, _ := json.Marshal(row)
	for _, text := range [][]byte{shown, kept, row.Sealed} {
		if bytes.Contains(text, []byte(standInKey)) || bytes.Contains(text, []byte(standInPath)) {
			t.Fatalf("the key or address is readable in %s", text)
		}
	}
	same(t, "calls", nil, s.requests(), []string{"GET " + standInPath + "/connection Bearer " + standInKey, "GET " + standInPath + "/connection Bearer " + standInKey})
}

func TestSealedUnderItsOwnLabel(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	f.connect(t, s)
	row, _ := f.repo.ConnectedService(t.Context(), 1)
	key, _ := credential.NewCipher(bytes.Repeat([]byte{7}, 32))
	n := key.NonceSize()
	for _, label := range []string{"kitandbard/default/notify-channel", "kitandbard/default/api-key-secret", ""} {
		if _, err := key.Open(nil, row.Sealed[:n], row.Sealed[n:], []byte(label)); err == nil {
			t.Fatalf("a connection opens under %q", label)
		}
	}
	if plain, err := key.Open(nil, row.Sealed[:n], row.Sealed[n:], []byte(additionalData)); err != nil || !bytes.Contains(plain, []byte(standInKey)) {
		t.Fatal("the connection does not open under its own label", err)
	}
	// A row sealed with another master key lists without a key and fails as key_unreadable.
	other, _ := credential.NewCipher(bytes.Repeat([]byte{9}, 32))
	row.Sealed = other.Seal(row.Sealed[:n:n], row.Sealed[:n], []byte(`{"base":"http://audio.example","key":"k"}`), []byte(additionalData))
	f.repo.rows[1] = row
	list, err := f.Connections(t.Context())
	if err != nil || len(list) != 1 || list[0].HasKey {
		t.Fatal(list, err)
	}
	if _, err := f.Sources(t.Context(), 1); !failed(err, FailSealed) {
		t.Fatal(err)
	}
	if checked, err := f.Check(t.Context(), 1); err != nil || checked.LastStatus != FailSealed || checked.LastOKAt != 1800000000000 {
		t.Fatal(checked, err)
	}
}

func TestAtMostEightConnections(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	for range MaxConnections {
		f.connect(t, s)
	}
	before := len(s.requests())
	if _, err := f.Connect(t.Context(), Input{Address: s.base(), Key: standInKey}); err != ErrTooMany {
		t.Fatal(err)
	}
	if len(s.requests()) != before {
		t.Fatal("a ninth service was called before it was refused")
	}
	if err := f.Remove(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove(t.Context(), 3); err != ErrNotFound {
		t.Fatal(err)
	}
	if list, _ := f.Connections(t.Context()); len(list) != MaxConnections-1 {
		t.Fatal(len(list))
	}
}

func TestCheckRecordsWhenItWorkedAndWhyItDidNot(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	status, body := http.StatusOK, `{"format":"media-connection","version":1,"name":"Shelf","profiles":[{"id":"media-catalog","major":1,"features":["covers"]}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	answers := func(code int, text string) {
		mu.Lock()
		defer mu.Unlock()
		status, body = code, text
		f.now = f.now.Add(time.Minute)
	}
	want, err := f.Connect(t.Context(), Input{Address: server.URL, Key: standInKey, Name: "Mine"})
	same(t, "connect", err, want.LastOKAt, f.now.UnixMilli())
	for _, step := range []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusUnauthorized, `{"error":"key_invalid","message":"that key was withdrawn on Tuesday"}`, FailKey},
		{http.StatusForbidden, `{"error":"not_granted"}`, FailGrant},
		{http.StatusServiceUnavailable, `{"error":"unavailable"}`, FailUnavailable},
		{http.StatusOK, `{"format":"media-connection","version":1,"name":"Shelf","profiles":[]}`, FailProfile},
	} {
		// A failed check says why and when, and leaves the last good time and the features alone.
		answers(step.status, step.body)
		want.LastStatus, want.LastAt = step.want, f.now.UnixMilli()
		checked, err := f.Check(t.Context(), want.ID)
		same(t, step.want, err, checked, want)
	}
	// A check that works keeps what the catalog offers now, and never the service's new name.
	answers(http.StatusOK, `{"format":"media-connection","version":1,"name":"Renamed","profiles":[{"id":"media-catalog","major":1,"features":["covers","per-part","not a feature!"]}]}`)
	want.LastStatus, want.LastAt, want.LastOKAt, want.Features = StatusOK, f.now.UnixMilli(), f.now.UnixMilli(), []string{"covers", "per-part"}
	checked, err := f.Check(t.Context(), want.ID)
	same(t, "working again", err, checked, want)
	server.Close()
	f.now = f.now.Add(time.Minute)
	want.LastStatus, want.LastAt = FailUnreachable, f.now.UnixMilli()
	checked, err = f.Check(t.Context(), want.ID)
	same(t, "gone", err, checked, want)
	if _, err := f.Check(t.Context(), 99); err != ErrNotFound || strings.Contains(f.logs.String(), "Tuesday") {
		t.Fatal("an unknown connection was checked, or a service's own words were logged", err)
	}
}

// Nothing that is logged, and no error that is returned, holds the key, the address past
// its host, a stream's address or what a service said.
func TestKeyAddressAndStreamsNeverReachALogOrAnError(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	ctx, id := t.Context(), connection.ID
	streams, err := f.Streams(ctx, id, "item-17", StreamRequest{Listener: "listener-1", Layout: LayoutSingle})
	if err != nil || len(streams) != 1 {
		t.Fatal(err)
	}
	var failures []error
	note := func(_ any, err error) { failures = append(failures, err) }
	note(f.Streams(ctx, id, "item-17", StreamRequest{Listener: "listener-9"}))
	note(f.Streams(ctx, id, "item-18", StreamRequest{Layout: LayoutPerPart}))
	note(f.Item(ctx, id, "item-99"))
	note(f.Cover(ctx, id, "item-17"))
	note(f.Connect(ctx, Input{Address: s.base(), Key: "not-the-key"}))
	note(f.Connect(ctx, Input{Address: "http://169.254.169.254/private-path", Key: standInKey}))
	s.Close()
	note(f.Sources(ctx, id))
	note(f.Check(ctx, id))
	f.logger.Info("values", "input", Input{Address: s.base(), Key: standInKey}, "secret", secret{Base: s.base(), Key: standInKey},
		"target", testTarget(t, s.base(), standInKey), "stream", streams[0], "streams", streams, "options", Options{})
	text := f.logs.String()
	for _, err := range failures {
		if err != nil {
			text += "\n" + err.Error()
		}
	}
	if !strings.Contains(text, `"reason":"listener_unavailable"`) || !strings.Contains(text, `"reason":"unreachable"`) || !strings.Contains(text, "[REDACTED]") {
		t.Fatalf("the failures were not logged by code:\n%s", text)
	}
	for _, private := range []string{standInKey, "not-the-key", standInPath, "private-path", "k3P9xQ2a", "audio.example", "Bearer", strings.TrimPrefix(s.URL, "http://")} {
		if strings.Contains(text, private) {
			t.Fatalf("%q was logged or returned:\n%s", private, text)
		}
	}
}

func TestBrowsingRefusesWhatIsNotAnIDOrAChoice(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	id, ctx := f.connect(t, s).ID, t.Context()
	before := len(s.requests())
	for name, err := range map[string]error{
		"item":      second(f.Item(ctx, id, "../connection")),
		"cover":     second(f.Cover(ctx, id, "item-17/../../x")),
		"icon":      second(f.SourceIcon(ctx, id, "")),
		"streams":   second(f.Streams(ctx, id, "a b", StreamRequest{})),
		"listener":  second(f.Streams(ctx, id, "item-17", StreamRequest{Listener: "sam&layout=per_part"})),
		"layout":    second(f.Streams(ctx, id, "item-17", StreamRequest{Layout: "double"})),
		"source":    second(f.Items(ctx, id, ItemFilter{Source: "shelf&kind=music"})),
		"kind":      second(f.Items(ctx, id, ItemFilter{Kind: "games"})),
		"unknown":   second(f.Sources(ctx, 404)),
		"streams 0": second(f.Streams(ctx, 0, "item-17", StreamRequest{})),
	} {
		want := ErrInvalid
		if name == "unknown" || name == "streams 0" {
			want = ErrNotFound
		}
		if err != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(s.requests()) != before {
		t.Fatal("a refused request reached the service", s.requests()[before:])
	}
}

func second[T any](_ T, err error) error { return err }

func TestLoggedValuesAreRedacted(t *testing.T) {
	var out bytes.Buffer
	slog.New(slog.NewTextHandler(&out, nil)).Info("x", "a", Input{Key: "k1"}, "b", secret{Key: "k2"}, "c", target{key: "k3"}, "d", Stream{URL: "http://u4"}, "e", Options{}, "f", Streams{{URL: "http://u4"}})
	if strings.Count(out.String(), "[REDACTED]") != 6 || strings.Contains(out.String(), "k1") || strings.Contains(out.String(), "u4") {
		t.Fatal(out.String())
	}
}
