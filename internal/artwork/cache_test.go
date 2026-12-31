package artwork

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func animatedFixture(t *testing.T) []byte {
	t.Helper()
	palette := color.Palette{color.Transparent, color.RGBA{R: 255, A: 255}}
	first := image.NewPaletted(image.Rect(0, 0, 16, 16), palette)
	second := image.NewPaletted(image.Rect(0, 0, 16, 16), palette)
	second.SetColorIndex(8, 8, 1)
	var buffer bytes.Buffer
	if err := gif.EncodeAll(&buffer, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{7, 13}, LoopCount: 4}); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestOriginalAnimatedBytesSurviveCacheAndRestartWithoutNetwork(t *testing.T) {
	root := t.TempDir()
	data := animatedFixture(t)
	var calls atomic.Int32
	now := func() time.Time { return time.Unix(1800000000, 0) }
	c, err := New(t.Context(), Options{Root: root, Limit: 4 << 20, Now: now, Fetch: func(context.Context, string) ([]byte, error) { calls.Add(1); return data, nil }})
	if err != nil {
		t.Fatal(err)
	}
	source := "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh"
	local := c.URL(source, "2026-10-26T00:00:00Z")
	if local != c.URL(source, "1792972800000") {
		t.Fatal("equivalent version hints split the cache")
	}
	key := strings.TrimPrefix(local, "/api/v1/artwork/")
	for range 2 {
		got, mediaType, err := c.Read(t.Context(), key)
		if err != nil || mediaType != "image/gif" || !bytes.Equal(got, data) {
			t.Fatal("original animation changed", err)
		}
	}
	if calls.Load() != 1 || c.Status().Ready != 1 {
		t.Fatal("cached image was downloaded again")
	}
	assertArtworkRestart(t, root, source, key, data)
	if c.URL(source, "changed") == local {
		t.Fatal("changed version reused immutable URL")
	}
}

func assertArtworkRestart(t *testing.T, root, source, key string, data []byte) {
	t.Helper()
	restarted, err := New(t.Context(), Options{Root: root, Limit: 4 << 20, Now: func() time.Time { return time.Unix(1800000000, 0) }, Fetch: func(context.Context, string) ([]byte, error) {
		t.Error("restart cache contacted network")
		return nil, errors.New("offline")
	}})
	if err != nil {
		t.Fatal(err)
	}
	restarted.URL(source, "1792972800000")
	got, _, err := restarted.Read(t.Context(), key)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("restart lost original bytes")
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(got))
	if err != nil || len(decoded.Image) != 2 || decoded.LoopCount != 4 || decoded.Delay[1] != 13 {
		t.Fatal("animation frames or timing changed")
	}
}

func TestConcurrentMissesShareDownloadAndWaiterCancellation(t *testing.T) {
	data := animatedFixture(t)
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	c, err := New(t.Context(), Options{Root: t.TempDir(), Limit: 4 << 20, Now: time.Now, Fetch: func(ctx context.Context, _ string) ([]byte, error) {
		calls.Add(1)
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return data, nil
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimPrefix(c.URL("https://card-content.yotoplay.com/art", "v1"), "/api/v1/artwork/")
	done := make(chan error, 1)
	go func() { _, _, err := c.Read(t.Context(), key); done <- err }()
	<-started
	waiter, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := c.Read(waiter, key); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled waiter did not leave")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Read(t.Context(), key); err != nil || calls.Load() != 1 {
		t.Fatal("waiter canceled shared owner or duplicated fetch")
	}
}

func TestUntrustedReferencesAndActiveFilesNeverEnterCache(t *testing.T) {
	c, err := New(t.Context(), Options{Root: t.TempDir(), Limit: 4 << 20, Now: time.Now, Fetch: func(context.Context, string) ([]byte, error) { return []byte(`<svg onload="private-script"/>`), nil }})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"http://cdn.yoto.io/art", "https://evil.test/art", "https://fake.yotoplay.com/art", "https://cdn.yoto.io/art?token=secret"} {
		if c.URL(raw, "") != "" {
			t.Fatal("unsafe reference registered")
		}
	}
	for _, key := range []string{"../private", strings.Repeat("A", 64), strings.Repeat("z", 64)} {
		if _, _, err := c.Read(t.Context(), key); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("unsafe filename admitted")
		}
	}
	local := c.URL("https://cdn.yoto.io/art", "")
	if _, _, err := c.Read(t.Context(), strings.TrimPrefix(local, "/api/v1/artwork/")); err == nil {
		t.Fatal("active image format cached")
	}
	if c.Status().Ready != 0 || c.Status().Failed != 1 || c.Status().Bytes != 0 {
		t.Fatal("invalid file reached disk")
	}
}

func TestPruneOnlyRemovesUnusedHashFiles(t *testing.T) {
	root := t.TempDir()
	data := animatedFixture(t)
	at := time.Unix(2000000000, 0)
	c, err := New(t.Context(), Options{Root: root, Limit: 4 << 20, Now: func() time.Time { return at }, Fetch: func(context.Context, string) ([]byte, error) { return data, nil }})
	if err != nil {
		t.Fatal(err)
	}
	old := c.URL("https://cdn.yoto.io/old", "")
	keep := c.URL("https://cdn.yoto.io/current", "")
	for _, local := range []string{old, keep} {
		if err := c.Warm(t.Context(), local); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "unrelated.txt"), []byte("leave alone"), 0o600); err != nil {
		t.Fatal(err)
	}
	at = at.Add(48 * time.Hour)
	c.URL("https://cdn.yoto.io/current", "")
	if err := c.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(old, "/api/v1/artwork/"))); !os.IsNotExist(err) {
		t.Fatal("unused file retained")
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(keep, "/api/v1/artwork/"))); err != nil {
		t.Fatal("current file pruned")
	}
	if _, err := os.Stat(filepath.Join(root, "unrelated.txt")); err != nil {
		t.Fatal("unrelated file removed")
	}
}
