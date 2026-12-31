package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/media"
	"kitandbard/internal/modules"
)

type fakeMedia struct {
	saved    []string
	settings media.Settings
	file     string
}

func (f *fakeMedia) Available() bool                                  { return true }
func (f *fakeMedia) Settings(context.Context) (media.Settings, error) { return f.settings, nil }
func (f *fakeMedia) SaveSettings(_ context.Context, s media.Settings) error {
	f.settings = s
	return nil
}
func (f *fakeMedia) Usage(context.Context) (int64, error) { return 42, nil }
func (f *fakeMedia) List(context.Context) ([]media.Item, error) {
	return []media.Item{{ID: 7, Kind: "audio", Name: "song.mp3", ContentType: "audio/mpeg", Bytes: 42, CreatedAt: time.UnixMilli(1), UsedAt: time.UnixMilli(2)}}, nil
}
func (f *fakeMedia) Save(_ context.Context, kind, name, contentType string, r io.Reader) (media.Item, error) {
	body, _ := io.ReadAll(r)
	f.saved = append(f.saved, kind+"|"+name+"|"+contentType+"|"+string(body))
	return media.Item{ID: 8, Kind: kind, Name: name, ContentType: contentType, Bytes: int64(len(body))}, nil
}
func (f *fakeMedia) Open(_ context.Context, id int64) (*os.File, media.Item, error) {
	if id != 7 {
		return nil, media.Item{}, media.ErrNotFound
	}
	file, err := os.Open(f.file)
	return file, media.Item{ID: 7, ContentType: "audio/mpeg"}, err
}
func (f *fakeMedia) Delete(_ context.Context, id int64) error {
	if id != 7 {
		return media.ErrNotFound
	}
	return nil
}

func mediaFixture(t *testing.T) (*accountFixture, *fakeMedia) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "song")
	if err := os.WriteFile(path, []byte("ID3 audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := &fakeMedia{settings: media.Settings{Enabled: true}, file: path}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) {
			o.Modules, o.Media, o.StudioVault, o.Artwork = modules.Both, files, o.Vault, fakeArtwork{}
		})
	return f, files
}

func upload(t *testing.T, f *accountFixture, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/studio/media?kind=audio&name=song.mp3", strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	return w
}

func TestStudioMediaUploadTakesFilesNotForms(t *testing.T) {
	f, files := mediaFixture(t)
	if w := upload(t, f, "audio/mpeg", "ID3 bytes"); w.Code != 200 || len(files.saved) != 1 || files.saved[0] != "audio|song.mp3|audio/mpeg|ID3 bytes" {
		t.Fatalf("%d %s %v", w.Code, w.Body, files.saved)
	}
	for _, simple := range []string{"text/plain", "multipart/form-data; boundary=x", "application/x-www-form-urlencoded", ""} {
		if w := upload(t, f, simple, "x"); w.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("%q admitted: %d", simple, w.Code)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/builder/drafts", strings.NewReader("x"))
	r.Header.Set("Content-Type", "audio/mpeg")
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("a file type on another route: %d", w.Code)
	}
}

func TestStudioMediaListSettingsFileAndDelete(t *testing.T) {
	f, files := mediaFixture(t)
	w := f.request(t, "GET", "/api/v1/studio/media", "")
	var list StudioMediaList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || !list.Available || !list.Enabled || list.UsedBytes != 42 || len(list.Items) != 1 ||
		list.Items[0].URL != "/api/v1/studio/media/7/file" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/studio/media/settings", `{"enabled":true,"limit_bytes":1000}`); w.Code != 200 || files.settings.LimitBytes != 1000 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	checkMediaFileAndDelete(t, f)
}

func checkMediaFileAndDelete(t *testing.T, f *accountFixture) {
	t.Helper()
	w := f.request(t, "GET", "/api/v1/studio/media/7/file", "")
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Studio original Cache-Control = %q, want no-store", got)
	}
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), []byte("ID3 audio")) || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w := f.request(t, "DELETE", "/api/v1/studio/media/7", "{}"); w.Code != http.StatusNoContent {
		t.Fatalf("%d", w.Code)
	}
	if w := f.request(t, "DELETE", "/api/v1/studio/media/9", "{}"); w.Code != http.StatusNotFound {
		t.Fatalf("%d", w.Code)
	}
}
