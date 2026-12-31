package media_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"kitandbard/internal/media"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
)

func newService(t *testing.T, available bool) (*media.Service, string) {
	t.Helper()
	root := t.TempDir()
	rt, err := storage.OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	dir := filepath.Join(root, "studio-media")
	s, err := media.New(media.Options{Dir: dir, Store: rt.Studio, Now: func() time.Time { return time.UnixMilli(1800000000000) }, Available: available})
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestKeepsEachFileOnceAndDeletesIt(t *testing.T) {
	s, dir := newService(t, true)
	set, err := s.Settings(t.Context())
	if err != nil || !set.Enabled || set.LimitBytes != 0 {
		t.Fatalf("default settings %+v %v: on, no limit", set, err)
	}
	pic := pngBytes(t)
	first, err := s.Save(t.Context(), media.KindPicture, "../dir/cat.png", "text/html", bytes.NewReader(pic))
	if err != nil || first.ContentType != "image/png" || first.Name != "cat.png" || first.Bytes != int64(len(pic)) {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := s.Save(t.Context(), media.KindPicture, "copy.png", "image/png", bytes.NewReader(pic))
	if err != nil || again.ID != first.ID {
		t.Fatalf("the same picture is kept once: %+v %v", again, err)
	}
	f, it, err := s.Open(t.Context(), first.ID)
	if err != nil || it.SHA256 != first.SHA256 {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if !bytes.Equal(got, pic) {
		t.Fatal("read back differs")
	}
	if err := s.Delete(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, first.SHA256)); !os.IsNotExist(err) {
		t.Fatal("file left on disk")
	}
}

func TestRefusesWhatItShouldNotKeep(t *testing.T) {
	s, _ := newService(t, true)
	if _, err := s.Save(t.Context(), media.KindPicture, "x.png", "image/png", strings.NewReader("<html><script>")); !errors.Is(err, media.ErrInvalid) {
		t.Fatalf("a page called a picture: %v", err)
	}
	if _, err := s.Save(t.Context(), media.KindAudio, "x.exe", "application/x-msdownload", strings.NewReader("MZ")); !errors.Is(err, media.ErrInvalid) {
		t.Fatalf("not audio: %v", err)
	}
	if err := s.SaveSettings(t.Context(), media.Settings{Enabled: true, LimitBytes: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(t.Context(), media.KindAudio, "long.mp3", "audio/mpeg", strings.NewReader(strings.Repeat("a", 11))); !errors.Is(err, media.ErrFull) {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := s.Save(t.Context(), media.KindAudio, "short.mp3", "audio/mpeg", strings.NewReader("aaaa")); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSettings(t.Context(), media.Settings{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(t.Context(), media.KindAudio, "a.mp3", "audio/mpeg", strings.NewReader("b")); !errors.Is(err, media.ErrDisabled) {
		t.Fatalf("turned off: %v", err)
	}
}

// Fail after some bytes have reached the temporary file. No partial upload or
// catalog row may remain, and a permission error must keep its own meaning.
func checkSpaceError(t *testing.T, cause error) {
	t.Helper()
	s, dir := newService(t, true)
	for _, tc := range []struct{ cause, want error }{{cause, media.ErrFull}, {os.ErrPermission, os.ErrPermission}} {
		failure := &os.PathError{Op: "write", Path: "fixture", Err: tc.cause}
		body := io.MultiReader(strings.NewReader("ID3 partial"), iotest.ErrReader(failure))
		_, err := s.Save(t.Context(), media.KindAudio, "sound.mp3", "audio/mpeg", body)
		if !errors.Is(err, tc.want) {
			t.Errorf("save returned %v, want %v", err, tc.want)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("temporary files after failed writes: %v, %v", entries, err)
	}
	if items, err := s.List(t.Context()); err != nil || len(items) != 0 {
		t.Errorf("saved files after failed writes: %v, %v", items, err)
	}
}

func TestHostedStudioKeepsNothing(t *testing.T) {
	s, dir := newService(t, false)
	if set, _ := s.Settings(t.Context()); set.Enabled {
		t.Fatal("on in a deployment that turned it off")
	}
	if err := s.SaveSettings(t.Context(), media.Settings{Enabled: true}); !errors.Is(err, media.ErrDisabled) {
		t.Fatal(err)
	}
	if _, err := s.Save(t.Context(), media.KindAudio, "a.mp3", "audio/mpeg", strings.NewReader("b")); !errors.Is(err, media.ErrDisabled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("folder made")
	}
}
