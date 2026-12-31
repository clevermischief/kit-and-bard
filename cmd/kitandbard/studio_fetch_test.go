package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/media"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
	"kitandbard/internal/studio"
	"kitandbard/internal/webfile"
)

// The fetcher the app is made with never calls this machine itself, and the site
// there is never asked. An https site here would be refused for its certificate anyway;
// the answer says the address was blocked, which only the guarded client gives.
func TestTheWiredFetcherNeverCallsThisMachine(t *testing.T) {
	var asked atomic.Int32
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte("ID3 a file on this machine"))
	}))
	defer site.Close()
	web := newWebFiles()
	if !web.Valid(site.URL + "/a.mp3") {
		t.Fatal("an https address is one a file may be asked for at")
	}
	if _, err := web.Open(t.Context(), site.URL+"/a.mp3"); !errors.Is(err, webfile.ErrBlocked) || asked.Load() != 0 {
		t.Fatalf("this machine's own address: %v, asked %d times", err, asked.Load())
	}
	for address, want := range map[string]bool{
		"http://192.168.1.20:8080/a.mp3": true,
		"http://example.org/a.mp3":       false,
		"http://127.0.0.1/a.mp3":         false,
		"https://user:key@example.org/a": false,
	} {
		if web.Valid(address) != want {
			t.Errorf("%s: valid %v, want %v", address, !want, want)
		}
	}
	if web.opts.MaxBytes != media.MaxAudioBytes || web.opts.Stall <= 0 {
		t.Fatalf("%+v", web.opts)
	}
}

// studioFiles is Studio files in a folder of their own, kept until the test ends.
func studioFiles(t *testing.T) *media.Service {
	t.Helper()
	root := t.TempDir()
	rt, err := storage.OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	files, err := media.New(media.Options{Dir: filepath.Join(root, "studio-media"), Store: rt.Studio, Now: time.Now, Available: true})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A fetched file is kept as audio in Studio files.
func TestAFetchedFileIsKeptInStudioFiles(t *testing.T) {
	files := studioFiles(t)
	song := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bytes.Repeat([]byte("song"), 500)...)
	id, err := keptAudio{files}.KeepAudio(t.Context(), "Bedtime Song.mp3", "audio/mpeg", bytes.NewReader(song))
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	list, err := files.List(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if got := list[0]; got.ID != id || got.Kind != media.KindAudio || got.Name != "Bedtime Song.mp3" || got.Bytes != int64(len(song)) {
		t.Fatalf("%+v", got)
	}
}

// Studio files' refusals are told apart: no room, or turned off.
func TestWhyStudioFilesDidNotKeepAFetchedFile(t *testing.T) {
	files := studioFiles(t)
	keeper := keptAudio{files}
	song := bytes.Repeat([]byte("song"), 500)
	if err := files.SaveSettings(t.Context(), media.Settings{Enabled: true, LimitBytes: 1000}); err != nil {
		t.Fatal(err)
	}
	if _, err := keeper.KeepAudio(t.Context(), "Second.mp3", "audio/mpeg", bytes.NewReader(song)); !errors.Is(err, studio.ErrKeepFull) {
		t.Fatal("no room:", err)
	}
	if err := files.SaveSettings(t.Context(), media.Settings{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if keeper.Keeping(t.Context()) {
		t.Fatal("keeping while turned off")
	}
	if _, err := keeper.KeepAudio(t.Context(), "Third.mp3", "audio/mpeg", bytes.NewReader(song)); !errors.Is(err, studio.ErrKeepOff) {
		t.Fatal("turned off:", err)
	}
}
