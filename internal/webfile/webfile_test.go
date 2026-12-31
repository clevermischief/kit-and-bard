package webfile

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/streams"
)

// These tests fetch from a site made here, on this machine. The guarded client refuses this
// machine's own addresses, which TestTheServerNeverCallsItself shows; the others use a
// plain client that follows no redirects, and allow any address.
func plain() Options {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return Options{Client: client, MaxBytes: 1 << 20, Stall: 5 * time.Second, Allow: func(*url.URL) bool { return true }}
}

// mp3 is n bytes that start as a tagged MP3 does and go on with a pattern.
func mp3(n int) []byte {
	data := make([]byte, n)
	copy(data, "ID3\x04\x00\x00\x00\x00\x00\x00")
	for i := 10; i < n; i++ {
		data[i] = byte(i*7 + i/251)
	}
	return data
}

// A file of 300,000 bytes arrives whole, byte for byte, with the name at the end of its
// address and the type of its ending. The site is told who asks and is sent nothing else.
func TestAFileArrivesWhole(t *testing.T) {
	data := mp3(300_000)
	var seen http.Header
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	}))
	defer site.Close()
	file, err := Open(t.Context(), plain(), site.URL+"/music/Our%20Book.mp3?token=abc#part")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Body.Close() }()
	got, err := io.ReadAll(file.Body)
	if err != nil || sha256.Sum256(got) != sha256.Sum256(data) {
		t.Fatal("the file did not arrive as it was sent:", len(got), err)
	}
	if file.Name != "Our Book.mp3" || file.ContentType != "audio/mpeg" || file.Size != 300_000 {
		t.Fatalf("%+v", file)
	}
	if seen.Get("User-Agent") != UserAgent || seen.Get("Cookie") != "" || seen.Get("Authorization") != "" || seen.Get("Referer") != "" {
		t.Fatalf("the site was sent %v", seen)
	}
}

// Two redirects lead to the file. Six in a row are given up on. A redirect to an address
// that is not allowed is refused, and that address is never asked.
func TestRedirectsAreFollowedAndChecked(t *testing.T) {
	var asked atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/b", http.StatusFound) })
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/files/story.mp3", http.StatusSeeOther)
	})
	mux.HandleFunc("/files/story.mp3", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(mp3(2000)) })
	var rounds atomic.Int32
	mux.HandleFunc("/round/", func(w http.ResponseWriter, r *http.Request) {
		rounds.Add(1)
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/round/"))
		http.Redirect(w, r, "/round/"+strconv.Itoa(n+1), http.StatusFound)
	})
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/secret/keys.mp3", http.StatusFound)
	})
	mux.HandleFunc("/secret/", func(w http.ResponseWriter, _ *http.Request) { asked.Add(1); _, _ = w.Write(mp3(2000)) })
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://192.168.77.77/router.mp3", http.StatusFound)
	})
	site := httptest.NewServer(mux)
	defer site.Close()
	opts := plain()
	opts.Allow = func(u *url.URL) bool { return !strings.HasPrefix(u.Path, "/secret/") }

	file, err := Open(t.Context(), opts, site.URL+"/a")
	if err != nil || file.Name != "story.mp3" {
		t.Fatal(file, err)
	}
	_ = file.Body.Close()
	// The address and five redirects are asked: six requests, and no more.
	if _, err := Open(t.Context(), opts, site.URL+"/round/1"); !errors.Is(err, ErrRefused) || rounds.Load() != 6 {
		t.Fatal("six redirects:", err, rounds.Load())
	}
	if _, err := Open(t.Context(), opts, site.URL+"/away"); !errors.Is(err, ErrBlocked) || asked.Load() != 0 {
		t.Fatal("a redirect to an address that is not allowed:", err, asked.Load())
	}
	// A site that is not on the home network may not point the server into it.
	if _, err := Open(t.Context(), opts, site.URL+"/home"); !errors.Is(err, ErrBlocked) {
		t.Fatal("a redirect into the home network:", err)
	}
}

// What a site may answer with, and what becomes of it. Each case is one address.
func TestPagesFeedsAndOtherFilesAreRefused(t *testing.T) {
	type answer struct {
		kind string
		body []byte
		code int
	}
	m4b := append([]byte("\x00\x00\x00\x20ftypM4B \x00\x00\x00\x00M4B isomM4A mp42"), mp3(600)...)
	answers := map[string]answer{
		"/book.m4b":    {"audio/x-m4b", m4b, 200},
		"/untyped.m4b": {"application/octet-stream", m4b, 200},
		"/stream":      {"audio/ogg", append([]byte("OggS\x00\x02"), mp3(600)...), 200},
		"/page.mp3":    {"text/html; charset=utf-8", []byte("<!doctype html><html><body>Sign in"), 200},
		"/hidden.mp3":  {"application/octet-stream", []byte("<!DOCTYPE html><html><head><title>Download</title>"), 200},
		"/feed":        {"application/rss+xml", []byte("<?xml version=\"1.0\"?><rss>"), 200},
		"/files.zip":   {"application/zip", []byte("PK\x03\x04\x14\x00\x00\x00"), 200},
		"/paper.mp3":   {"application/octet-stream", []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj"), 200},
		"/data":        {"application/octet-stream", mp3(600), 200},
		"/empty.mp3":   {"audio/mpeg", nil, 200},
		"/gone.mp3":    {"audio/mpeg", mp3(600), 404},
		"/part.mp3":    {"audio/mpeg", mp3(600), 206},
		"/radio.mp3":   {"audio/mpeg", mp3(600), 200},
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := answers[r.URL.Path]
		w.Header().Set("Content-Type", a.kind)
		if r.URL.Path == "/radio.mp3" { // a station says its name; a file does not
			w.Header().Set("icy-name", "Story Radio")
		}
		w.WriteHeader(a.code)
		_, _ = w.Write(a.body)
	}))
	defer site.Close()
	for path, want := range map[string]any{
		"/book.m4b": "audio/mp4", "/untyped.m4b": "audio/mp4", "/stream": "audio/ogg",
		"/page.mp3": ErrNotAudio, "/hidden.mp3": ErrNotAudio, "/feed": ErrNotAudio, "/files.zip": ErrNotAudio, "/paper.mp3": ErrNotAudio,
		"/data": ErrNotAudio, "/empty.mp3": ErrNotAudio, "/gone.mp3": ErrRefused, "/part.mp3": ErrRefused, "/radio.mp3": ErrStream,
	} {
		file, err := Open(t.Context(), plain(), site.URL+path)
		if kind, ok := want.(string); ok {
			if err != nil || file.ContentType != kind {
				t.Fatalf("%s: %+v %v, want %s", path, file, err, kind)
			}
			_ = file.Body.Close()
			continue
		}
		if !errors.Is(err, want.(error)) || file != nil {
			t.Fatalf("%s: %v, want %v", path, err, want)
		}
	}
}

// A file that says it is over the limit is refused before any of it is read. One that says
// nothing and runs past the limit is stopped there: no more than the limit is handed on.
func TestAFileTooBigIsStopped(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stated.mp3" {
			w.Header().Set("Content-Length", strconv.Itoa(2<<20))
			_, _ = w.Write(mp3(4096))
			return
		}
		flusher := w.(http.Flusher)
		for range 40 { // 40 pieces of 64 KiB with no length stated: 2.5 MiB
			if _, err := w.Write(mp3(64 << 10)); err != nil {
				return
			}
			flusher.Flush()
		}
	}))
	defer site.Close()
	if _, err := Open(t.Context(), plain(), site.URL+"/stated.mp3"); !errors.Is(err, ErrTooBig) {
		t.Fatal("a file that says it is too big:", err)
	}
	file, err := Open(t.Context(), plain(), site.URL+"/unstated.mp3")
	if err != nil || file.Size != -1 {
		t.Fatal(file, err)
	}
	defer func() { _ = file.Body.Close() }()
	var got bytes.Buffer
	if _, err := io.Copy(&got, file.Body); !errors.Is(err, ErrTooBig) || got.Len() > 1<<20 {
		t.Fatal("a file that runs past the limit:", got.Len(), err)
	}
}

// A site that sends the start of a file and then nothing is left after the wait, and the
// connection is dropped so the site is not held either.
func TestASiteThatStopsSendingIsLeft(t *testing.T) {
	dropped := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(mp3(2000))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(dropped)
	}))
	defer site.Close()
	opts := plain()
	opts.Stall = 150 * time.Millisecond
	file, err := Open(t.Context(), opts, site.URL+"/slow.mp3")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Body.Close() }()
	started := time.Now()
	got, err := io.ReadAll(file.Body)
	if !errors.Is(err, ErrStalled) || len(got) != 2000 || time.Since(started) > 3*time.Second {
		t.Fatal("a site that stops sending:", len(got), err, time.Since(started))
	}
	select {
	case <-dropped:
	case <-time.After(3 * time.Second):
		t.Fatal("the connection was kept")
	}
}

// Which addresses a file may be fetched from: https anywhere; plain http only at an address
// or a name on the home network; never with a name and password, and never another scheme.
func TestAddressesAFileMayComeFrom(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://archive.org/download/a/a.mp3":             true,
		" https://example.org/a.mp3 ":                      true,
		"http://192.168.1.20:8080/a.mp3":                   true,
		"http://nas.local/books/a.m4b":                     true,
		"http://example.org/a.mp3":                         false,
		"http://localhost/a.mp3":                           false,
		"http://127.0.0.1/a.mp3":                           false,
		"https://user:secret@example.org/a.mp3":            false,
		"ftp://example.org/a.mp3":                          false,
		"file:///etc/passwd":                               false,
		"javascript:alert(1)":                              false,
		"example.org/a.mp3":                                false,
		"https:///a.mp3":                                   false,
		"https:example.org":                                false,
		"https://example.org/a\n.mp3":                      false,
		"https://example.org/" + strings.Repeat("a", 2100): false,
		"": false,
	} {
		u, err := Parse(raw, Address)
		if (err == nil) != want || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Fatalf("%q: %v, want allowed=%v", raw, err, want)
		}
		if err == nil && u.Fragment != "" {
			t.Fatal(u)
		}
	}
	if u, err := Parse("https://example.org/a.mp3#t=10", Address); err != nil || u.String() != "https://example.org/a.mp3" {
		t.Fatal(u, err)
	}
}

// With the client the server really uses, a site on this machine is never asked, whatever
// the address says: the dialler refuses it before a connection is made. The same site
// answers the plain client, so it is the guard that refused.
func TestTheServerNeverCallsItself(t *testing.T) {
	var asked atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked.Add(1); _, _ = w.Write(mp3(2000)) }))
	defer site.Close()
	guarded := plain()
	guarded.Client = streams.NewClient(true)
	port := site.URL[strings.LastIndex(site.URL, ":"):]
	for _, address := range []string{site.URL + "/a.mp3", "http://localhost" + port + "/a.mp3", "http://[::1]" + port + "/a.mp3", "http://0.0.0.0" + port + "/a.mp3",
		"http://169.254.169.254/latest/meta-data/a.mp3"} {
		if _, err := Open(t.Context(), guarded, address); !errors.Is(err, ErrBlocked) {
			t.Fatalf("%s: %v, want it blocked", address, err)
		}
	}
	if asked.Load() != 0 {
		t.Fatal("the site on this machine was asked", asked.Load(), "times")
	}
	file, err := Open(t.Context(), plain(), site.URL+"/a.mp3")
	if err != nil || asked.Load() != 1 {
		t.Fatal(err, asked.Load())
	}
	_ = file.Body.Close()
}

// A file is kept under one of the types Studio files takes: by its ending first, else by
// what its site calls it, under any of the names sites use. What says it is a page, a
// picture, a playlist or data is not audio, whatever it is named.
func TestTheTypeAFetchedFileIsKeptUnder(t *testing.T) {
	for _, c := range []struct{ name, stated, want string }{
		{"book.m4b", "application/octet-stream", "audio/mp4"},
		{"BOOK.MP3", "", "audio/mpeg"},
		{"download", "audio/x-m4a", "audio/mp4"},
		{"download", "audio/mp3; charset=binary", "audio/mpeg"},
		{"download", "application/ogg", "audio/ogg"},
		{"download", "Audio/X-WAV", "audio/wav"},
		{"download", "application/octet-stream", ""},
		{"stations.m3u", "audio/x-mpegurl", ""},
		{"download", "audio/x-mpegurl", ""},
		{"story.mp3", "text/html", ""},
		{"cover.mp3", "image/png", ""},
		{"feed.mp3", "application/rss+xml", ""},
		{"list.mp3", "application/json", ""},
		{"book.zip", "application/zip", ""},
		{"film.mp4", "video/mp4", ""},
	} {
		if got := AudioType(c.name, c.stated); got != c.want {
			t.Errorf("%s as %q: kept as %q, want %q", c.name, c.stated, got, c.want)
		}
	}
}

// A file is named by its site where the site names it, else by the end of its address. A
// name never carries a folder, whichever way its slashes lean, nor a control character.
func TestAFileIsNamedByItsSiteOrItsAddress(t *testing.T) {
	at := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	for _, c := range []struct{ disposition, address, want string }{
		{"", "https://archive.example/books/Our%20Book.mp3?key=abc", "Our Book.mp3"},
		{`attachment; filename="Bedtime Song.m4a"`, "https://archive.example/download?id=7", "Bedtime Song.m4a"},
		{`attachment; filename="../../etc/Bedtime Song.m4a"`, "https://archive.example/a.mp3", "Bedtime Song.m4a"},
		{`attachment; filename="C:\\Audio\\Test\\Bedtime Song.m4a"`, "https://archive.example/a.mp3", "Bedtime Song.m4a"},
		{"attachment; filename=\"Bed\ttime.mp3\"", "https://archive.example/a.mp3", "Bedtime.mp3"},
		{`attachment; filename=".."`, "https://archive.example/books/b.mp3", "b.mp3"},
		{"attachment", "https://archive.example/books/b.mp3", "b.mp3"},
		{"", "https://archive.example/", "audio"},
		{"", "https://archive.example", "audio"},
	} {
		if got := fileName(c.disposition, at(c.address)); got != c.want {
			t.Errorf("%q at %s: named %q, want %q", c.disposition, c.address, got, c.want)
		}
	}
}
