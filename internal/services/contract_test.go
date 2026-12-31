package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// examplesSHA256 pins the copy of the contract's examples kept in testdata. A new copy of
// the contract is taken up on purpose: replace the folder, read what changed, then change
// this.
const examplesSHA256 = "ebac1f302b4390014ed70da6ba4bf56727a084704a9417ef072a8a0b168f3007"

// wireRefusal is how a service says no. The caller acts on the status alone; this shape is
// here so the examples' refusals are read whole.
type wireRefusal struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	wireProgress
}

func TestContractCopyIsTheOnePinned(t *testing.T) {
	// Replay the same examples from the test fixtures and the integration guide.
	for _, path := range []string{"testdata/media-catalog/examples.json", "../../docs/contracts/media-catalog/examples.json"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != examplesSHA256 {
			t.Fatalf("%s changed (%s): take up the new contract on purpose, in both copies", path, hex.EncodeToString(sum[:]))
		}
	}
}

// strict reads a body into a client type and fails on any field the type does not know, so
// the types are shown to cover everything the examples carry.
func strict(t *testing.T, name string, raw []byte, into any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		t.Fatalf("%s does not parse with %T: %v", name, into, err)
	}
}

func TestEveryExampleParsesWithTheClientTypes(t *testing.T) {
	refusals := map[string]string{"invalid": FailRefused, "key_invalid": FailKey, "not_granted": FailGrant, "not_found": FailNotFound,
		"listener_unavailable": FailListener, "unavailable": FailUnavailable}
	for _, e := range examples(t) {
		path, _, _ := strings.Cut(e.Request.Path, "?")
		if len(e.Request.Body) > 0 {
			strict(t, e.Name+" request", e.Request.Body, &wireStreamRequest{})
		}
		switch {
		case e.Response.Status < 200 || e.Response.Status > 299:
			var refusal wireRefusal
			strict(t, e.Name, e.Response.Body, &refusal)
			if want, known := refusals[refusal.Error]; !known || statusFailure(e.Response.Status) != want {
				t.Fatalf("%s: status %d with %q is read as %q", e.Name, e.Response.Status, refusal.Error, statusFailure(e.Response.Status))
			}
		case path == "/connection":
			strict(t, e.Name, e.Response.Body, &wireConnection{})
		case path == "/sources":
			strict(t, e.Name, e.Response.Body, &wireSources{})
		case path == "/items":
			strict(t, e.Name, e.Response.Body, &wireItems{})
		case path == "/streams" || strings.HasSuffix(path, "/streams"):
			strict(t, e.Name, e.Response.Body, &wireStreams{})
		case strings.HasPrefix(path, "/items/"):
			strict(t, e.Name, e.Response.Body, &wireItem{})
		default:
			t.Fatalf("%s: no client type reads %s %s", e.Name, e.Request.Method, e.Request.Path)
		}
	}
}

func TestClientReadsTheExamplesFromAStandIn(t *testing.T) {
	s := newStandIn(t)
	c, at, ctx := testCatalog(), testTarget(t, s.base(), standInKey), t.Context()
	found, err := c.connection(ctx, at)
	same(t, "connection", err, found, offer{Name: "Household audio", Features: []string{"covers", "listeners", "source-icons"}, Grants: []string{"catalog"}})
	sources, err := c.sources(ctx, at)
	same(t, "sources", err, sources, []Source{{ID: "shelf", Name: "Home bookshelf", Kinds: []string{"audiobook"}, Icon: true},
		{ID: "tunes", Name: "Tunes", Kinds: []string{"audiobook", "music"}}})

	single := []string{LayoutSingle}
	lantern := Item{ID: "item-17", Source: "shelf", Kind: "audiobook", Title: "The Lantern Boat", Authors: []string{"Alex Reed"}, Narrators: []string{"Robin Lane"},
		AddedAt: 1793644200000, Series: "The River Books #2", Seconds: 17464, Available: true, Cover: true, Listeners: []Listener{{ID: "listener-1", Label: "Sam"}, {ID: "listener-2", Label: "Alex"}},
		Layouts: single, PartsCount: 21, Parts: []Part{}}
	songs := Item{ID: "item-18", Source: "tunes", Kind: "music", Title: "Harbour Songs", Authors: []string{"The Tide Band"}, Narrators: []string{},
		Seconds: 2280, Approximate: true, Available: true, Listeners: []Listener{}, Layouts: single, PartsCount: 12, Parts: []Part{}}
	loan := Item{ID: "item-19", Source: "tunes", Kind: "audiobook", Title: "The Returned Loan", Authors: []string{}, Narrators: []string{},
		Reason: "It is not on loan now.", Listeners: []Listener{}, Layouts: single, Parts: []Part{}}
	list, err := c.items(ctx, at, ItemFilter{})
	same(t, "items", err, list, ItemList{Items: []Item{lantern, songs, loan}})
	list, err = c.items(ctx, at, ItemFilter{Source: "shelf"})
	same(t, "items of one source", err, list, ItemList{Items: []Item{lantern}})

	detail := lantern
	detail.Description = "A boat, a lantern and a long way home.\n\nRead for the whole family."
	detail.Parts = []Part{{Number: 1, Title: "Opening Credits", Seconds: 42}, {Number: 2, Title: "The Harbour", Seconds: 815}, {Number: 3, Title: "The Crossing", Seconds: 720}}
	got, err := c.item(ctx, at, "item-17")
	same(t, "item", err, got, detail)
}

func TestClientAsksForAddressesAsTheExamplesDo(t *testing.T) {
	s := newStandIn(t)
	c, at, ctx := testCatalog(), testTarget(t, s.base(), standInKey), t.Context()
	streams, err := c.streams(ctx, at, "item-17", StreamRequest{Listener: "listener-1", Layout: LayoutSingle})
	if err != nil || len(streams) != 1 || streams[0] != (Stream{Title: "The Lantern Boat", URL: "https://audio.example/s/k3P9xQ2a", Format: "mp3"}) {
		t.Fatal(len(streams), err)
	}
	// No listener and no layout is an empty body: whoever's player it is, one address.
	if streams, err = c.streams(ctx, at, "item-17", StreamRequest{}); err != nil || len(streams) != 1 || streams[0].URL != "https://audio.example/s/Hq7mZ1cD" {
		t.Fatal(len(streams), err)
	}
	if _, err = c.streams(ctx, at, "item-17", StreamRequest{Listener: "listener-9"}); !failed(err, FailListener) {
		t.Fatal(err)
	}
	if _, err = c.streams(ctx, at, "item-18", StreamRequest{Layout: LayoutPerPart}); !failed(err, FailRefused) {
		t.Fatal(err)
	}
	if _, err = c.item(ctx, at, "item-99"); !failed(err, FailNotFound) {
		t.Fatal(err)
	}
	if _, err = c.sources(ctx, testTarget(t, s.base(), "not-the-key")); !failed(err, FailKey) {
		t.Fatal(err)
	}
}
