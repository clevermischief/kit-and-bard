package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A 409 on files with a Retry-After means "being prepared, ask again"; without one the title
// cannot be copied. The waits are the header's own meaning, held between a second and a minute.
func TestAConflictWithARetryAfterIsFilesBeingPrepared(t *testing.T) {
	for header, want := range map[string]Failure{
		"":                              {Code: FailFiles},
		"3":                             {Code: FailPreparing, Wait: 3 * time.Second},
		"0":                             {Code: FailPreparing, Wait: time.Second},
		"9999":                          {Code: FailPreparing, Wait: time.Minute},
		"Sat, 19 Dec 2026 20:00:00 GMT": {Code: FailPreparing, Wait: 5 * time.Second},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.WriteHeader(http.StatusConflict)
		}))
		c := catalog{caller{http: s.Client()}}
		to := target{base: base{origin: s.URL}, key: "key-1234567890"}
		_, list := c.files(t.Context(), to, "item-17", "")
		_, open := c.openFile(t.Context(), to, "item-17", "f1", "")
		s.Close()
		if !errors.Is(list, want) || !errors.Is(open, want) {
			t.Fatalf("%q: list %#v, bytes %#v, want %#v", header, list, open, want)
		}
	}
}

// The contract's own examples of a title that waits and one that is downloading are read as
// its table says; a service that says nothing, or nonsense, is still only waited for.
func TestAServiceSaysHowFarTheFilesAre(t *testing.T) {
	s := filesStandIn(t)
	to := testTarget(t, s.URL+"/apps/v1", standInKey)
	for item, want := range map[string]Progress{
		"item-21": {Waiting: true, Ahead: 2},
		"item-20": {Downloading: true, Received: 104857600, Total: 373293056},
	} {
		_, err := testCatalog().files(t.Context(), to, item, "")
		if !errors.Is(err, Failure{Code: FailPreparing, Wait: 3 * time.Second, Progress: want}) {
			t.Fatalf("%s: %#v", item, err)
		}
	}
	for body, want := range map[string]Progress{
		``:              {},
		`not json`:      {},
		`{"error":"x"}`: {},
		`{"state":"downloading","received_bytes":5}`:                           {Downloading: true, Received: 5},
		`{"state":"downloading","received_bytes":-5}`:                          {},
		`{"state":"downloading","received_bytes":5,"total_bytes":-1}`:          {},
		`{"state":"unpacking","ahead":1}`:                                      {Waiting: true, Ahead: 1},
		`{"state":"waiting","ahead":-1}`:                                       {},
		`{"state":"waiting","ahead":1` + strings.Repeat(" ", maxRefusal) + `}`: {},
	} {
		if got := progressOf(strings.NewReader(body)); got != want {
			t.Errorf("%.60q: %#v, want %#v", body, got, want)
		}
	}
}
