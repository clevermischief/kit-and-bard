package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/vault/credential"
)

// The stand-in catalog replays the contract's own examples (testdata/media-catalog), under
// a base path, to a caller that sends the right key.
const (
	standInKey  = "kb-test-key-0123456789"
	standInPath = "/apps/v1"
)

type exchange struct {
	Name    string `json:"name"`
	Request struct {
		Method string          `json:"method"`
		Path   string          `json:"path"`
		Body   json.RawMessage `json:"body"`
		Key    string          `json:"key"`
	} `json:"request"`
	Response struct {
		Status    int               `json:"status"`
		Body      json.RawMessage   `json:"body"`
		Headers   map[string]string `json:"headers"`
		BodyBytes int               `json:"body_bytes"` // audio of this many bytes
	} `json:"response"`
}

func examples(t *testing.T) []exchange {
	t.Helper()
	raw, err := os.ReadFile("testdata/media-catalog/examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Profile   string     `json:"profile"`
		Major     int        `json:"major"`
		Exchanges []exchange `json:"exchanges"`
	}
	if err := json.Unmarshal(raw, &file); err != nil || file.Profile != catalogProfile || file.Major != 1 || len(file.Exchanges) == 0 {
		t.Fatal("examples are not media-catalog, major 1", err)
	}
	return file.Exchanges
}

func sameJSON(a, b []byte) bool {
	var left, right any
	if len(a) == 0 {
		a = []byte("null")
	}
	if len(b) == 0 {
		b = []byte("null")
	}
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// standIn answers as the examples do. seen records each request's path and Authorization.
type standIn struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func (s *standIn) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

func (s *standIn) base() string { return s.URL + standInPath }

func newStandIn(t *testing.T) *standIn {
	t.Helper()
	// The catalog's examples come first: where both profiles show a call, its answer is given.
	return newStandInOf(t, append(examples(t), sessionExamples(t)...))
}

// sameRequest reports whether a request is the example's: the same method, path, body and
// query, in any order. formats=audio/mpeg, which this caller always sends, may be added.
func sameRequest(e exchange, r *http.Request, body []byte) bool {
	path, rawQuery, _ := strings.Cut(e.Request.Path, "?")
	want, err := url.ParseQuery(rawQuery)
	got := r.URL.Query()
	if got.Get("formats") == "audio/mpeg" && !want.Has("formats") {
		got.Del("formats")
	}
	return err == nil && e.Request.Method == r.Method && standInPath+path == r.URL.Path && reflect.DeepEqual(want, got) && sameJSON(e.Request.Body, body)
}

// keyOf is the key an example is sent with: the stand-in's own unless it names another.
func keyOf(e exchange) string {
	if e.Request.Key != "" {
		return e.Request.Key
	}
	return standInKey
}

// answerAs replies as an example does: audio of its length with its headers, or its JSON.
func answerAs(w http.ResponseWriter, e exchange, reply func(http.ResponseWriter, int, []byte)) {
	for name, value := range e.Response.Headers {
		w.Header().Set(name, value)
	}
	if e.Response.BodyBytes == 0 {
		reply(w, e.Response.Status, e.Response.Body)
		return
	}
	w.WriteHeader(e.Response.Status)
	_, _ = w.Write(bytes.Repeat([]byte{0xff}, e.Response.BodyBytes))
}

func newStandInOf(t *testing.T, all []exchange) *standIn {
	t.Helper()
	s := &standIn{}
	reply := func(w http.ResponseWriter, status int, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.seen = append(s.seen, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		s.mu.Unlock()
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key != standInKey && !slices.ContainsFunc(all, func(e exchange) bool { return keyOf(e) == key }) {
			reply(w, http.StatusUnauthorized, []byte(`{"error":"key_invalid"}`))
			return
		}
		for _, e := range all {
			if keyOf(e) == key && sameRequest(e, r, body) {
				answerAs(w, e, reply)
				return
			}
		}
		reply(w, http.StatusNotFound, []byte(`{"error":"not_found"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func testTarget(t *testing.T, address, key string) target {
	t.Helper()
	at, err := parseBase(address)
	if err != nil {
		t.Fatal(err)
	}
	return target{base: at, key: key}
}

func testCatalog() catalog { return catalog{caller{http: NewClient()}} }

// memoryRepo keeps connections as the Studio store does, limit included.
type memoryRepo struct {
	mu   sync.Mutex
	rows map[int64]Stored
	next int64
}

func (r *memoryRepo) ConnectedServices(context.Context) ([]Stored, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows := make([]Stored, 0, len(r.rows))
	for _, row := range r.rows {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b Stored) int { return int(a.ID - b.ID) })
	return rows, nil
}

func (r *memoryRepo) ConnectedService(_ context.Context, id int64) (Stored, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.rows[id]
	if !ok {
		return Stored{}, ErrNotFound
	}
	return row, nil
}

func (r *memoryRepo) CreateConnectedService(_ context.Context, row Stored) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.rows) >= MaxConnections {
		return 0, ErrTooMany
	}
	r.next++
	row.ID = r.next
	r.rows[row.ID] = row
	return row.ID, nil
}

func (r *memoryRepo) DeleteConnectedService(_ context.Context, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.rows[id]; !ok {
		return ErrNotFound
	}
	delete(r.rows, id)
	return nil
}

func (r *memoryRepo) RecordServiceCheck(_ context.Context, id int64, check Check) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.rows[id]
	if !ok {
		return ErrNotFound
	}
	row.LastStatus, row.LastAt = check.Status, check.At
	if check.Status == StatusOK {
		row.LastOKAt, row.Features, row.Grants, row.Reports = check.At, check.Features, check.Grants, check.Reports
	}
	r.rows[id] = row
	return nil
}

// fixture is a Service on a memory store with a clock the test moves and every log line
// kept, so a test can look for what must never be written.
type fixture struct {
	*Service
	repo *memoryRepo
	logs *bytes.Buffer
	now  time.Time
}

type patternReader byte

func (p patternReader) Read(out []byte) (int, error) {
	for i := range out {
		out[i] = byte(p)
	}
	return len(out), nil
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	key, err := credential.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{repo: &memoryRepo{rows: map[int64]Stored{}}, logs: &bytes.Buffer{}, now: time.UnixMilli(1800000000000)}
	logger := slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.Service, err = New(Options{Repository: f.repo, Client: NewClient(), Key: key, Random: patternReader(3), Now: func() time.Time { return f.now }, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) connect(t *testing.T, s *standIn) Connection {
	t.Helper()
	connection, err := f.Connect(t.Context(), Input{Address: s.base() + "/", Key: standInKey})
	if err != nil {
		t.Fatal(err)
	}
	return connection
}

func failed(err error, code string) bool {
	failure, ok := err.(Failure)
	return ok && failure.Code == code
}

// same fails the test unless a call worked and answered exactly what was expected.
func same(t *testing.T, name string, err error, got, want any) {
	t.Helper()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %v\n got %+v\nwant %+v", name, err, got, want)
	}
}
