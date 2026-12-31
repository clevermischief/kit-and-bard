package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// pagedCatalog serves total titles, size to an answer, with a cursor to the next.
func pagedCatalog(t *testing.T, total, size int, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
		page := struct {
			Items      []map[string]any `json:"items"`
			NextCursor *string          `json:"next_cursor"`
		}{Items: []map[string]any{}}
		for i := start; i < min(start+size, total); i++ {
			page.Items = append(page.Items, map[string]any{"id": fmt.Sprintf("item-%d", i), "source": "shelf", "kind": "audiobook",
				"title": fmt.Sprintf("Title %d", i), "availability": "available", "layouts": []string{"single"}})
		}
		if start+size < total {
			next := strconv.Itoa(start + size)
			page.NextCursor = &next
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestItemsFollowTheCursorAndStopAtTheCap(t *testing.T) {
	for _, test := range []struct {
		total, size, want, calls int
		truncated                bool
	}{
		{0, 500, 0, 1, false},
		{1200, 500, 1200, 3, false},
		{2000, 500, 2000, 4, false},  // exactly the cap: nothing was cut
		{2001, 500, 2000, 4, true},   // one more than the cap: the cursor says so, and it is not followed
		{9000, 500, 2000, 4, true},   // stops asking once the cap is reached and more is offered
		{5000, 3000, 2000, 1, true},  // one answer larger than the cap
		{150, 1, 100, 100, true},     // a service that hands out one title at a time is asked 100 times
		{2000, 2000, 2000, 1, false}, // one full answer
	} {
		var calls atomic.Int32
		server := pagedCatalog(t, test.total, test.size, &calls)
		list, err := testCatalog().items(t.Context(), testTarget(t, server.URL, standInKey), ItemFilter{})
		if err != nil || len(list.Items) != test.want || list.Truncated != test.truncated || int(calls.Load()) != test.calls {
			t.Errorf("%d titles by %d: %d read in %d calls, truncated %v, %v", test.total, test.size, len(list.Items), calls.Load(), list.Truncated, err)
		}
		if len(list.Items) > 0 && (list.Items[0].ID != "item-0" || list.Items[len(list.Items)-1].ID != fmt.Sprintf("item-%d", len(list.Items)-1)) {
			t.Errorf("%d titles by %d: out of order", test.total, test.size)
		}
	}
}

func TestItemsSendTheFilterWithEveryPageAndEndOnABadCursor(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	round := `"next_cursor":"again"`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"items":[{"id":"a","title":"A","availability":"available","layouts":["single"]},{"id":"a","title":"A again"}],%s}`, round)
	}))
	defer server.Close()
	at := testTarget(t, server.URL, standInKey)
	next := func(tail string) {
		mu.Lock()
		defer mu.Unlock()
		round = tail
	}
	if _, err := testCatalog().items(t.Context(), at, ItemFilter{Source: "shelf", Kind: "music"}); !failed(err, FailAnswer) {
		t.Fatal("a cursor that comes round again was followed for ever", err)
	}
	mu.Lock()
	asked := slices.Clone(queries)
	mu.Unlock()
	if !slices.Equal(asked, []string{"kind=music&source=shelf", "cursor=again&kind=music&source=shelf"}) {
		t.Fatal(asked)
	}
	next(`"next_cursor":"` + strings.Repeat("c", maxCursor+1) + `"`)
	if _, err := testCatalog().items(t.Context(), at, ItemFilter{}); !failed(err, FailAnswer) {
		t.Fatal(err)
	}
	next(`"next_cursor":7`)
	if _, err := testCatalog().items(t.Context(), at, ItemFilter{}); !failed(err, FailAnswer) {
		t.Fatal(err)
	}
	// No cursor at all is the end, and a title sent twice is listed once.
	next(`"later":true`)
	if list, err := testCatalog().items(t.Context(), at, ItemFilter{}); err != nil || len(list.Items) != 1 || list.Truncated {
		t.Fatal(list, err)
	}
}

func TestTitlesAreReadTolerantlyAndBounded(t *testing.T) {
	long := strings.Repeat("é", 600)
	raw := `{"items":[
		{"id":"ok","source":"shelf","kind":"audiobook","title":"  Plain  ","availability":"available","layouts":["single","per_part","triple","single"],"unknown_field":{"deep":[1]},
		 "authors":["A","",` + strconv.Quote(long) + `],"duration_seconds":90.6,"listeners":[{"id":"l1","label":"Sam"},{"id":"l1","label":"Sam again"},{"id":"bad id","label":"X"},{"id":"l2","label":""}],"parts_count":3},
		{"id":"bare","title":"Bare"},
		{"id":"odd","source":"not an id","kind":"hologram","title":` + strconv.Quote(long) + `,"availability":"on loan","duration_seconds":-5,"parts_count":-1,"cover":true},
		{"id":"no title","title":""},
		{"id":"..","title":"Walks a path"},
		{"title":"No id"}
	],"next_cursor":null}`
	server := httptest.NewServer(answer("application/json", []byte(raw)))
	defer server.Close()
	list, err := testCatalog().items(t.Context(), testTarget(t, server.URL, standInKey), ItemFilter{})
	none := []string{}
	same(t, "titles", err, list.Items, []Item{
		{ID: "ok", Source: "shelf", Kind: "audiobook", Title: "Plain", Authors: []string{"A", strings.Repeat("é", maxPerson)}, Narrators: none, Seconds: 91, Approximate: true,
			Available: true, Listeners: []Listener{{ID: "l1", Label: "Sam"}}, Layouts: []string{LayoutSingle, LayoutPerPart}, PartsCount: 3, Parts: []Part{}},
		// Only an id and a name: it can be listed, and cannot be picked, having no word that it is available.
		{ID: "bare", Kind: "other", Title: "Bare", Authors: none, Narrators: none, Listeners: []Listener{}, Layouts: []string{LayoutSingle}, Parts: []Part{}},
		{ID: "odd", Kind: "other", Title: strings.Repeat("é", maxTitle), Authors: none, Narrators: none, Cover: true, Listeners: []Listener{}, Layouts: []string{LayoutSingle}, Parts: []Part{}},
	})
}

func TestCardFormatFromTheContentType(t *testing.T) {
	for contentType, want := range map[string]string{
		"audio/mpeg": "mp3", "Audio/MPEG": "mp3", "audio/mpeg; charset=binary": "mp3", "audio/aac": "aac", "audio/mp4": "aac", "audio/mp4; codecs=\"mp4a.40.2\"": "aac",
		"audio/ogg": "", "audio/flac": "", "audio/x-mpegurl": "", "application/octet-stream": "", "": "", "audio/": "", "mp3": "", "audio/mpeg3": "",
	} {
		if got := CardFormat(contentType); got != want {
			t.Errorf("%q: %q, want %q", contentType, got, want)
		}
	}
}

func streamsAnswer(t *testing.T, body string, item string, req StreamRequest) (Streams, error) {
	t.Helper()
	server := httptest.NewServer(answer("application/json", []byte(body)))
	defer server.Close()
	return testCatalog().streams(t.Context(), testTarget(t, server.URL, standInKey), item, req)
}

func TestStreamsNameEachPartAndRefuseWhatWasNotAskedFor(t *testing.T) {
	parts := `{"streams":[
		{"id":"s1","item":"book","url":"http://192.168.1.10:7461/s/aaa","content_type":"audio/mp4","title":"Book","part":{"number":1,"title":"Opening"}},
		{"id":"s2","item":"book","url":"https://audio.example/s/bbb?t=1","content_type":"audio/ogg","title":"Book","part":{"number":2,"title":""}},
		{"id":"s3","url":"https://audio.example/s/ccc","title":"","new_field":1}]}`
	streams, err := streamsAnswer(t, parts, "book", StreamRequest{Layout: LayoutPerPart})
	want := Streams{{Title: "Opening", URL: "http://192.168.1.10:7461/s/aaa", Format: "aac"}, {Title: "Book 2", URL: "https://audio.example/s/bbb?t=1", Format: ""}, {URL: "https://audio.example/s/ccc"}}
	if err != nil || !slices.Equal(streams, want) {
		t.Fatal(len(streams), err)
	}
	one := func(fields string) string {
		return `{"streams":[{"id":"s","item":"book","url":"https://audio.example/s/x","content_type":"audio/mpeg","title":"Book"` + fields + `}]}`
	}
	sam := StreamRequest{Listener: "sam"}
	for name, test := range map[string]struct {
		body string
		req  StreamRequest
		ok   bool
	}{
		"the listener asked for":      {one(`,"listener":{"id":"sam","label":"Sam"}`), sam, true},
		"no listener named back":      {one(``), sam, true},
		"another listener":            {one(`,"listener":{"id":"alex","label":"Alex"}`), sam, false},
		"a listener nobody asked for": {one(`,"listener":{"id":"sam","label":"Sam"}`), StreamRequest{}, false},
		"another title":               {strings.Replace(one(``), `"item":"book"`, `"item":"other"`, 1), sam, false},
		"no streams":                  {`{"streams":[]}`, sam, false},
		"no list":                     {`{}`, sam, false},
		"not an address":              {strings.Replace(one(``), "https://audio.example/s/x", "audio.example/s/x", 1), sam, false},
		"a file":                      {strings.Replace(one(``), "https://audio.example/s/x", "file:///music/a.mp3", 1), sam, false},
		"a script":                    {strings.Replace(one(``), "https://audio.example/s/x", "javascript:alert(1)", 1), sam, false},
		"a name and password":         {strings.Replace(one(``), "https://audio.example/s/x", "https://u:p@audio.example/s/x", 1), sam, false},
		"a space":                     {strings.Replace(one(``), "https://audio.example/s/x", "https://audio.example/s/x y", 1), sam, false},
	} {
		streams, err := streamsAnswer(t, test.body, "book", test.req)
		if test.ok && (err != nil || len(streams) != 1 || streams[0].Format != "mp3") {
			t.Errorf("%s: %v", name, err)
		}
		if !test.ok && !failed(err, FailAnswer) {
			t.Errorf("%s: accepted, %v", name, err)
		}
	}
}

func TestSourcesDropWhatCannotBeShownOrAskedFor(t *testing.T) {
	raw := `{"sources":[{"id":"shelf","name":" Home bookshelf ","kinds":["audiobook","audiobook","games"],"icon":true},{"id":"shelf","name":"Twice"},
		{"id":"no name","name":"Bad id"},{"id":"empty","name":" "},{"id":"plain","name":"Plain"}]}`
	server := httptest.NewServer(answer("application/json", []byte(raw)))
	defer server.Close()
	sources, err := testCatalog().sources(t.Context(), testTarget(t, server.URL, standInKey))
	same(t, "sources", err, sources, []Source{{ID: "shelf", Name: "Home bookshelf", Kinds: []string{"audiobook", "other"}, Icon: true}, {ID: "plain", Name: "Plain", Kinds: []string{}}})
}

// A date that cannot be read is no date: the title stays in the list and is ordered by name.
func TestWhenATitleWasAdded(t *testing.T) {
	for text, want := range map[string]int64{
		"2026-11-02T18:30:00Z": 1793644200000, "2026-11-02T19:30:00+01:00": 1793644200000,
		"": 0, "2026-11-02": 0, "yesterday": 0, "1901-01-01T00:00:00Z": 0,
	} {
		item, ok := itemFrom(wireItem{ID: "item-1", Title: "A title", AddedAt: text})
		if !ok || item.AddedAt != want {
			t.Errorf("added_at %q is read as %d (kept: %v), want %d", text, item.AddedAt, ok, want)
		}
	}
}
