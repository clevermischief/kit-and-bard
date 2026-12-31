package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// sessionExamplesSHA256 pins the copy of the playback-sessions examples kept in testdata.
// A new copy of the contract is taken up on purpose, in both copies.
const sessionExamplesSHA256 = "3ca2064908a789584e2ada6bc24c2eddd64488420747cf49d55d51f8280e8ee1"

func sessionExamples(t *testing.T) []exchange {
	t.Helper()
	raw, err := os.ReadFile("testdata/playback-sessions/examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Profile   string     `json:"profile"`
		Major     int        `json:"major"`
		Exchanges []exchange `json:"exchanges"`
	}
	if err := json.Unmarshal(raw, &file); err != nil || file.Profile != "playback-sessions" || file.Major != 1 || len(file.Exchanges) == 0 {
		t.Fatal("examples are not playback-sessions, major 1", err)
	}
	return file.Exchanges
}

func TestSessionContractCopyIsTheOnePinned(t *testing.T) {
	for _, path := range []string{"testdata/playback-sessions/examples.json", "../../docs/contracts/playback-sessions/examples.json"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != sessionExamplesSHA256 {
			t.Fatalf("%s changed (%s): take up the new contract on purpose, in both copies", path, hex.EncodeToString(sum[:]))
		}
	}
}

func TestEverySessionExampleParsesWithTheClientTypes(t *testing.T) {
	for _, e := range sessionExamples(t) {
		switch path, _, _ := strings.Cut(e.Request.Path, "?"); {
		case e.Response.Status < 200 || e.Response.Status > 299:
			strict(t, e.Name, e.Response.Body, &wireRefusal{})
		case path == "/connection":
			strict(t, e.Name, e.Response.Body, &wireConnection{})
		case path == "/sessions":
			strict(t, e.Name, e.Response.Body, &wireSessions{})
		case strings.HasSuffix(path, "/rate"):
			strict(t, e.Name+" request", e.Request.Body, &wireRate{})
			strict(t, e.Name, e.Response.Body, &wireSpeeds{})
		case strings.HasPrefix(path, "/sessions/"):
			strict(t, e.Name+" request", e.Request.Body, &wireSkip{})
			strict(t, e.Name, e.Response.Body, &wireDone{})
		default:
			t.Fatalf("%s: no client type reads %s %s", e.Name, e.Request.Method, e.Request.Path)
		}
	}
}

func TestSessionsAndAddressesAreReadFromAStandIn(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	connection := f.connect(t, s)

	sessions, err := f.Sessions(t.Context(), connection.ID)
	book := Session{ID: "session-6", Item: "item-17", Listener: Listener{ID: "listener-1", Label: "Sam"}, HeardOn: []string{"stream-41.part-1"},
		Part: 2, PartTitle: "Chapter 1", PartClock: &Clock{Position: 4400 * time.Millisecond, Length: 1057700 * time.Millisecond},
		ItemClock: &Clock{Position: 16 * time.Second, Length: 24749 * time.Second}, Rate: 1, Read: f.now,
		Controls: []string{"play", "pause", "skip", "previous", "next", "rate"}}
	song := Session{ID: "session-7", Item: "item-18", HeardOn: []string{"item-18"}, Paused: true, Part: 3, PartTitle: "Third Song",
		PartClock: &Clock{Position: 61 * time.Second, Length: 140 * time.Second}, Rate: 1, Read: f.now, Controls: []string{}}
	same(t, "sessions", err, sessions, []Session{book, song})

	addresses, err := f.Addresses(t.Context(), connection.ID)
	same(t, "addresses", err, addresses, []Address{
		{ID: "stream-40", Item: "item-17", URL: "https://audio.example/s/Hq7mZ1cD"},
		{ID: "stream-41", Item: "item-17", URL: "https://audio.example/s/k3P9xQ2a", Listener: "listener-1"},
		{ID: "stream-50", Item: "item-18", URL: "https://audio.example/s/Wn4tR8yb"}})
	if logs := f.logs.String(); strings.Contains(logs, "audio.example") || strings.Contains(logs, "Sam") {
		t.Fatalf("a read wrote an address or a listener: %s", logs)
	}
}

// answering serves one fixed answer to every call, as a service of its own would.
func answering(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestWhatDoesNotFollowTheContractIsLeftOut(t *testing.T) {
	body := `{"sessions": [
		{"id": "ok", "item_id": "item-1", "state": "playing", "stream_ids": ["a", "not an id", "b"], "rate": 99,
		 "part": {"number": 0, "title": "No such part"},
		 "clocks": [{"scope": "part", "position_ms": -5}, {"scope": "item", "position_ms": 1500}, {"scope": "item", "position_ms": 9}, {"scope": "other", "position_ms": 1}]},
		{"id": "bad state", "item_id": "item-1", "state": "playing"},
		{"id": "stopped", "item_id": "item-1", "state": "stopped"},
		{"id": "no-item", "state": "playing"}]}`
	at := time.UnixMilli(1800000000000)
	sessions, err := testCatalog().sessions(t.Context(), testTarget(t, answering(t, http.StatusOK, body).URL, standInKey), func() time.Time { return at })
	same(t, "sessions", err, sessions, []Session{{ID: "ok", Item: "item-1", HeardOn: []string{"a", "b"}, ItemClock: &Clock{Position: 1500 * time.Millisecond}, Rate: 1, Read: at, Controls: []string{}}})

	listed := `{"streams": [
		{"id": "s1", "item": "item-1", "url": "http://10.0.0.5/s/abc/chapter-2.mp3", "part": {"number": 2, "title": "Two"}, "listener": {"id": "l1", "label": "Sam"}},
		{"id": "s2", "item": "item-1", "url": "ftp://10.0.0.5/s/abc"},
		{"id": "", "item": "item-1", "url": "http://10.0.0.5/s/abd"},
		{"id": "s4", "url": "http://10.0.0.5/s/abe"}]}`
	addresses, err := testCatalog().addresses(t.Context(), testTarget(t, answering(t, http.StatusOK, listed).URL, standInKey))
	same(t, "addresses", err, addresses, []Address{{ID: "s1", Item: "item-1", URL: "http://10.0.0.5/s/abc/chapter-2.mp3", Listener: "l1", Part: 2}})
}

func TestAServiceThatDoesNotLetThisKeySeeSessionsIsNotNews(t *testing.T) {
	// A catalog whose key reads titles and nothing else.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/connection") {
			_, _ = w.Write([]byte(`{"format":"media-connection","version":1,"name":"Shelf","profiles":[{"id":"media-catalog","major":1,"features":[]}],"grants":["catalog"]}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"not_granted"}`))
	}))
	t.Cleanup(server.Close)
	f := newFixture(t)
	connection, err := f.Connect(t.Context(), Input{Address: server.URL + "/", Key: standInKey})
	if err != nil {
		t.Fatal(err)
	}
	f.logs.Reset()
	if _, err := f.Sessions(t.Context(), connection.ID); !failed(err, FailGrant) {
		t.Fatal(err)
	}
	if f.logs.Len() != 0 {
		t.Fatalf("a missing grant was logged: %s", f.logs.String())
	}
	// Any other call's failure is logged by its code, as the catalog's calls are.
	if _, err := f.Addresses(t.Context(), connection.ID); !failed(err, FailGrant) || !strings.Contains(f.logs.String(), FailGrant) {
		t.Fatal(err, f.logs.String())
	}
}

// TestAgainstALiveService reads a real connected service when one is named, and is skipped
// otherwise: the ordinary run is offline. KB_LIVE_SERVICE is the service's base address and
// KB_LIVE_SERVICE_KEY its key. It checks what the examples cannot: that the ids a service
// lists for its addresses are the ids its sessions say they are heard on. With
// KB_LIVE_EXPECT_BEHIND set, a speaker must be on an earlier part's address than the part
// the sound is in, and the service must list the address of that later part.
func TestAgainstALiveService(t *testing.T) {
	base, key := os.Getenv("KB_LIVE_SERVICE"), os.Getenv("KB_LIVE_SERVICE_KEY")
	if base == "" || key == "" {
		t.Skip("no live service is named")
	}
	f := newFixture(t)
	f.now = time.Now()
	connection, err := f.Connect(t.Context(), Input{Address: base, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	addresses, err := f.Addresses(t.Context(), connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := f.Sessions(t.Context(), connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	behind := 0
	for _, session := range sessions {
		t.Logf("a session in part %d of %d addresses heard, part clock %v, title clock %v, rate %v", session.Part, len(session.HeardOn), session.PartClock, session.ItemClock, session.Rate)
		behind += speakersBehind(t, session, addresses)
	}
	if os.Getenv("KB_LIVE_EXPECT_BEHIND") != "" && behind == 0 {
		t.Fatalf("no speaker is behind the sound: %d sessions, %d addresses", len(sessions), len(addresses))
	}
}

// speakersBehind counts the addresses a session is heard on that are for an earlier part
// than the sound is in. Every address must be one the service lists for the session's title
// and listener, and the later part must have an address of its own.
func speakersBehind(t *testing.T, session Session, addresses []Address) int {
	t.Helper()
	find := func(match func(Address) bool) (Address, bool) {
		for _, address := range addresses {
			if match(address) {
				return address, true
			}
		}
		return Address{}, false
	}
	behind := 0
	for _, id := range session.HeardOn {
		heard, listed := find(func(a Address) bool { return a.ID == id })
		if !listed || heard.Item != session.Item || heard.Listener != session.Listener.ID {
			t.Fatalf("a session is heard on an address the service does not list for its title and listener")
		}
		if heard.Part == 0 || session.Part <= heard.Part {
			continue
		}
		if _, next := find(func(a Address) bool {
			return a.Item == heard.Item && a.Listener == heard.Listener && a.Part == session.Part
		}); !next {
			t.Fatalf("the sound is in part %d and the service lists no address for it", session.Part)
		}
		behind++
	}
	return behind
}
