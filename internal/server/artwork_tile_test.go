package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

func busyCover(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 400, 634))
	random := rand.New(rand.NewPCG(5, 6))
	for i := range img.Pix {
		img.Pix[i] = uint8(random.IntN(256))
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	img.Set(0, 0, color.NRGBA{A: 255})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestCoverTileServedAsPrivateImmutableWebP(t *testing.T) {
	cover := busyCover(t)
	var asked []string
	cache, err := artwork.New(t.Context(), artwork.Options{Root: t.TempDir(), Limit: 8 << 20, Now: time.Now,
		Fetch: func(_ context.Context, raw string) ([]byte, error) { asked = append(asked, raw); return cover, nil }})
	if err != nil {
		t.Fatal(err)
	}
	f := testAccounts(t, "none", "http://example.com")
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Artwork: cache}})
	if err != nil {
		t.Fatal(err)
	}
	local := cache.CoverURL("https://card-content.yotoplay.com/yoto/pub/invented?width=250", "")
	w := f.request(t, "GET", local, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Body.Len()*4 > len(cover) ||
		!strings.Contains(w.Header().Get("Cache-Control"), "private") || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Header().Get("ETag") == "" {
		t.Fatalf("tile answered %d %s, %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}
	if len(asked) != 1 || !strings.HasSuffix(asked[0], "?width=360") {
		t.Fatalf("fetched %v, want the cover at the dashboard width", asked)
	}
	old := strings.TrimSuffix(local, artwork.TileVariant) + "tile0"
	if w := f.request(t, "GET", old, ""); w.Code != 404 {
		t.Fatal("an unknown tile recipe was served")
	}
	if w := f.request(t, "GET", "/api/v1/artwork/"+strings.Repeat("a", 64)+"/"+artwork.TileVariant, ""); w.Code != 404 || len(asked) != 1 {
		t.Fatal("an unregistered tile contacted the provider")
	}
}

func TestCoverTileRequiresAdministrator(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	if w := f.request(t, "GET", "/api/v1/artwork/"+strings.Repeat("a", 64)+"/"+artwork.TileVariant, ""); w.Code != 401 {
		t.Fatal("a private tile bypassed dashboard login")
	}
}

func TestLibraryAnswersCompressWhenAccepted(t *testing.T) {
	f, _ := libraryFixture(t, "none")
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/library", "/api/v1/library/contents"} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com"+path, nil)
		r.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
			t.Fatalf("%s answered %d without gzip", path, w.Code)
		}
		reader, err := gzip.NewReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil || !json.Valid(body) {
			t.Fatal(path, "did not decompress to JSON", err)
		}
		if plain := f.request(t, "GET", path, ""); plain.Header().Get("Content-Encoding") != "" || !json.Valid(plain.Body.Bytes()) {
			t.Fatal(path, "compressed for a browser that did not ask")
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for header, want := range map[string]bool{
		"gzip": true, "deflate, gzip, br": true, "GZIP;q=0.5": true, "gzip; q=1.0": true,
		"": false, "br": false, "gzip;q=0": false, "gzip;q=0.000": false, "x-gzip": false,
	} {
		if acceptsGzip(header) != want {
			t.Fatalf("acceptsGzip(%q) != %v", header, want)
		}
	}
}
