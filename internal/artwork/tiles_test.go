package artwork

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gen2brain/webp"
)

// coverFixture is a busy picture, so PNG cannot squeeze it and a tile must.
func coverFixture(t *testing.T, w, h int, corners bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	random := rand.New(rand.NewPCG(1, 2))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(random.IntN(256)), G: uint8(x), B: uint8(y), A: 255})
		}
	}
	if corners { // a cut corner, as some covers have
		for y := range 12 {
			for x := range 12 {
				img.Set(x, y, color.NRGBA{})
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type tileSource struct {
	mu   sync.Mutex
	urls []string
	data []byte
}

func (s *tileSource) fetch(_ context.Context, raw string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls = append(s.urls, raw)
	return s.data, nil
}

func (s *tileSource) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.urls...)
}

func tileCache(t *testing.T, root string, source *tileSource, now func() time.Time) *Cache {
	t.Helper()
	c, err := New(t.Context(), Options{Root: root, Limit: 16 << 20, Now: now, Fetch: source.fetch})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func tileKey(t *testing.T, local string) string {
	t.Helper()
	key, ok := strings.CutSuffix(strings.TrimPrefix(local, "/api/v1/artwork/"), "/"+TileVariant)
	if !ok || !ValidKey(key) {
		t.Fatalf("not a tile address: %q", local)
	}
	return key
}

func decodeTile(t *testing.T, data []byte, mediaType string) image.Image {
	t.Helper()
	if mediaType != "image/webp" {
		t.Fatalf("tile is %s, not WebP", mediaType)
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestCoverTileIsSmallWebPAtDashboardWidthAndSurvivesRestart(t *testing.T) {
	root, source := t.TempDir(), &tileSource{data: coverFixture(t, 500, 792, false)}
	c := tileCache(t, root, source, time.Now)
	local := c.CoverURL("https://card-content.yotoplay.com/yoto/pub/abc?width=250", "1792972800000")
	key := tileKey(t, local)
	data, mediaType, err := c.Tile(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeTile(t, data, mediaType).Bounds(); got.Dx() != 360 || got.Dy() != 570 {
		t.Fatalf("tile is %v, want 360×570", got)
	}
	if len(data)*4 > len(source.data) {
		t.Fatalf("tile of %d bytes is not much smaller than the %d-byte original", len(data), len(source.data))
	}
	if calls := source.calls(); len(calls) != 1 || calls[0] != "https://card-content.yotoplay.com/yoto/pub/abc?width=360" {
		t.Fatalf("fetched %v, want the cover at the dashboard width", calls)
	}
	original, originalType, err := c.Read(t.Context(), key)
	if err != nil || originalType != "image/png" || !bytes.Equal(original, source.data) {
		t.Fatal("making a tile changed the original", err)
	}
	restarted := tileCache(t, root, &tileSource{}, time.Now)
	again, _, err := restarted.Tile(t.Context(), key)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatal("restart did not serve the stored tile", err)
	}
}

func TestTileKeepsTransparencyAndLeavesAnimationAlone(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{{"corners", coverFixture(t, 400, 634, true)}, {"animated", animatedFixture(t)}}
	for _, test := range cases {
		source := &tileSource{data: test.data}
		c := tileCache(t, t.TempDir(), source, time.Now)
		data, mediaType, err := c.Tile(t.Context(), tileKey(t, c.CoverURL("https://card-content.yotoplay.com/yoto/pub/"+test.name, "")))
		if err != nil {
			t.Fatal(test.name, err)
		}
		if test.name == "animated" {
			if mediaType != "image/gif" || !bytes.Equal(data, test.data) {
				t.Fatal("an animated original was converted")
			}
			continue
		}
		if _, _, _, a := decodeTile(t, data, mediaType).At(0, 0).RGBA(); a != 0 {
			t.Fatal("a transparent corner became opaque")
		}
	}
}

func TestDefaultMyoCoverIsOneFileForEveryCard(t *testing.T) {
	still := image.NewPaletted(image.Rect(0, 0, 784, 1248), color.Palette{color.Black, color.White})
	for i := range still.Pix {
		still.Pix[i] = uint8(rand.New(rand.NewPCG(uint64(i), 3)).IntN(2))
	}
	var data bytes.Buffer
	if err := gif.Encode(&data, still, nil); err != nil {
		t.Fatal(err)
	}
	source := &tileSource{data: data.Bytes()}
	c := tileCache(t, t.TempDir(), source, time.Now)
	first := c.CoverURL("https://cdn.yoto.io/myo-cover/bee_green.gif?width=250", "1792972800000")
	if second := c.CoverURL("https://cdn.yoto.io/myo-cover/bee_green.gif?width=250", "1793000000000"); second != first {
		t.Fatal("two cards with the same default cover got two copies")
	}
	tile, mediaType, err := c.Tile(t.Context(), tileKey(t, first))
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeTile(t, tile, mediaType).Bounds(); got.Dx() != 360 || got.Dy() != 573 {
		t.Fatalf("default cover tile is %v, want 360×573", got)
	}
	if calls := source.calls(); len(calls) != 1 || calls[0] != "https://cdn.yoto.io/myo-cover/bee_green.gif" {
		t.Fatalf("fetched %v", calls)
	}
}

func TestConcurrentTileRequestsShareOneCopy(t *testing.T) {
	source := &tileSource{data: coverFixture(t, 400, 634, false)}
	c := tileCache(t, t.TempDir(), source, time.Now)
	local := c.CoverURL("https://card-content.yotoplay.com/yoto/pub/shared", "")
	var wg sync.WaitGroup
	var failures atomic.Int32
	results := make([][]byte, 6)
	for i := range results {
		wg.Go(func() {
			data, _, err := c.Tile(t.Context(), tileKey(t, local))
			if err != nil {
				failures.Add(1)
			}
			results[i] = data
		})
	}
	wg.Wait()
	if failures.Load() != 0 || len(source.calls()) != 1 {
		t.Fatal("concurrent requests downloaded again or failed")
	}
	for _, data := range results[1:] {
		if !bytes.Equal(data, results[0]) {
			t.Fatal("concurrent requests got different tiles")
		}
	}
	if err := c.Warm(t.Context(), local); err != nil || len(source.calls()) != 1 {
		t.Fatal("warming a made tile did more work", err)
	}
}

func TestDamagedTileIsMadeAgain(t *testing.T) {
	root, source := t.TempDir(), &tileSource{data: coverFixture(t, 400, 634, false)}
	c := tileCache(t, root, source, time.Now)
	key := tileKey(t, c.CoverURL("https://card-content.yotoplay.com/yoto/pub/damaged", ""))
	if err := c.Warm(t.Context(), "/api/v1/artwork/"+key+"/"+TileVariant); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, TileVariant, key), []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, mediaType, err := c.Tile(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	decodeTile(t, data, mediaType)
}

func TestPruneRemovesTileWithItsOriginal(t *testing.T) {
	root, source := t.TempDir(), &tileSource{data: coverFixture(t, 400, 634, false)}
	at := time.Unix(1800000000, 0)
	c := tileCache(t, root, source, func() time.Time { return at })
	key := tileKey(t, c.CoverURL("https://card-content.yotoplay.com/yoto/pub/gone", ""))
	if _, _, err := c.Tile(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	stored := c.Status().Bytes
	at = at.Add(25 * time.Hour)
	for _, path := range []string{filepath.Join(root, key), filepath.Join(root, TileVariant, key)} {
		if err := os.Chtimes(path, at.Add(-25*time.Hour), at.Add(-25*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, TileVariant, key)); !os.IsNotExist(err) {
		t.Fatal("tile outlived its original")
	}
	if c.Status().Bytes != 0 || stored == 0 {
		t.Fatalf("byte count %d after pruning, %d before", c.Status().Bytes, stored)
	}
}

func TestShrinkAveragesPremultipliedPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		for y := range 2 {
			src.Set(x, y, color.NRGBA{R: 200, A: 255})
		}
	}
	src.Set(3, 0, color.NRGBA{G: 255, A: 0})
	src.Set(3, 1, color.NRGBA{G: 255, A: 0})
	got := shrink(src, 2).(*image.RGBA)
	if got.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("shrunk to %v", got.Bounds())
	}
	if left := got.RGBAAt(0, 0); left != (color.RGBA{R: 200, A: 255}) {
		t.Fatalf("solid half became %v", left)
	}
	if right := got.RGBAAt(1, 0); right.G != 0 || right.A != 128 || right.R != 100 {
		t.Fatalf("half-transparent half became %v; hidden colour leaked in or alpha lost", right)
	}
	if shrink(src, 8) != image.Image(src) {
		t.Fatal("a narrow picture was enlarged")
	}
	for _, split := range taps(360, 638) {
		total := 0.0
		for _, part := range split {
			total += part.weight
		}
		if total < 0.9999 || total > 1.0001 {
			t.Fatalf("weights add up to %v", total)
		}
	}
}
