package server

import (
	"context"
	"strings"
	"testing"

	"kitandbard/internal/studio"
)

// fetchBuilder is the fake builder that also fetches a file from a web address.
type fetchBuilder struct {
	fakeBuilder
	off       bool
	started   []string
	cancelled []string
}

func (b *fetchBuilder) FetchOffered(context.Context) bool { return !b.off }

func (b *fetchBuilder) StartFetch(_ context.Context, address string) (studio.FetchJob, error) {
	switch {
	case b.off:
		return studio.FetchJob{}, studio.ErrNoFetch
	case !strings.HasPrefix(address, "https://"):
		return studio.FetchJob{}, studio.ErrInvalid
	case len(b.started) == 2:
		return studio.FetchJob{}, studio.ErrFetchBusy
	}
	b.started = append(b.started, address)
	return studio.FetchJob{ID: "f1", State: studio.FetchWaiting}, nil
}

func (b *fetchBuilder) FetchJob(id string) (studio.FetchJob, error) {
	switch id {
	case "f1":
		return studio.FetchJob{ID: "f1", State: studio.FetchFetching, Name: "Our Book.mp3", Received: 4096, Total: 70000}, nil
	case "f2":
		return studio.FetchJob{ID: "f2", State: studio.FetchReady, Name: "Our Book.mp3", Received: 70000, Total: -1, Media: 12}, nil
	case "f3":
		return studio.FetchJob{ID: "f3", State: studio.FetchFailed, Error: studio.FetchFailBlocked}, nil
	}
	return studio.FetchJob{}, studio.ErrFetchUnknown
}

func (b *fetchBuilder) CancelFetch(id string) (studio.FetchJob, error) {
	if id != "f1" {
		return studio.FetchJob{}, studio.ErrFetchUnknown
	}
	b.cancelled = append(b.cancelled, id)
	return studio.FetchJob{ID: "f1", State: studio.FetchFetching}, nil
}

// A fetch is started with the address the parent gave and followed by its id: how far it
// has got, the file's id in Studio files once it is there, or why it failed.
func TestBuilderFetchRoutes(t *testing.T) {
	source := &fetchBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "POST", "/api/v1/builder/fetches", `{"address":"https://archive.example/a.mp3?key=1"}`)
	if w.Code != 202 || !strings.Contains(w.Body.String(), `"id":"f1"`) || !strings.Contains(w.Body.String(), `"state":"waiting"`) || source.started[0] != "https://archive.example/a.mp3?key=1" {
		t.Fatal(w.Code, w.Body, source.started)
	}
	for path, wants := range map[string][]string{
		"/api/v1/builder/fetches/f1": {`"state":"fetching"`, `"name":"Our Book.mp3"`, `"received":4096`, `"total":70000`, `"media":0`, `"error":""`},
		"/api/v1/builder/fetches/f2": {`"state":"ready"`, `"total":-1`, `"media":12`},
		"/api/v1/builder/fetches/f3": {`"state":"failed"`, `"error":"fetch_blocked"`},
	} {
		w := f.request(t, "GET", path, "")
		for _, want := range wants {
			if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
				t.Fatalf("%s: %d %s, want %s", path, w.Code, w.Body, want)
			}
		}
	}
	if w := f.request(t, "POST", "/api/v1/builder/fetches/f1/cancel", `{}`); w.Code != 200 || len(source.cancelled) != 1 {
		t.Fatal(w.Code, w.Body, source.cancelled)
	}
}

// What cannot be started or found says why, and a draft list says whether the server
// fetches at all.
func TestBuilderFetchRefusals(t *testing.T) {
	source := &fetchBuilder{started: []string{"one", "two"}}
	f := builderFixture(t, source)
	for _, c := range []struct{ method, path, body, want string }{
		{"POST", "/api/v1/builder/fetches", `{"address":"https://archive.example/a.mp3"}`, `429 "error":"fetch_busy"`},
		{"POST", "/api/v1/builder/fetches", `{"address":"ftp://archive.example/a.mp3"}`, `400 "error":"fetch_invalid"`},
		{"POST", "/api/v1/builder/fetches", `{"address":""}`, `400 "error":"fetch_invalid"`},
		{"GET", "/api/v1/builder/fetches/nobody", "", `404 "error":"fetch_unknown"`},
		{"POST", "/api/v1/builder/fetches/nobody/cancel", `{}`, `404 "error":"fetch_unknown"`},
	} {
		code, body, _ := strings.Cut(c.want, " ")
		if w := f.request(t, c.method, c.path, c.body); w.Result().Status[:3] != code || !strings.Contains(w.Body.String(), body) {
			t.Fatalf("%s %s: %d %s, want %s", c.method, c.path, w.Code, w.Body, c.want)
		}
	}
	if w := f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fetching":true`) {
		t.Fatal(w.Code, w.Body)
	}
	source.off = true
	if w := f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fetching":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/fetches", `{"address":"https://archive.example/a.mp3"}`); w.Code != 503 || !strings.Contains(w.Body.String(), "fetch_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
	// A builder that cannot fetch at all says the same, and does not offer it.
	plain := builderFixture(t, &fakeBuilder{})
	if w := plain.request(t, "POST", "/api/v1/builder/fetches", `{"address":"https://archive.example/a.mp3"}`); w.Code != 503 || !strings.Contains(w.Body.String(), "fetch_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
	if w := plain.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fetching":false`) {
		t.Fatal(w.Code, w.Body)
	}
}
