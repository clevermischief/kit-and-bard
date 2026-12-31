package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/modules"
)

func TestArtworkServesOriginalBytesWithPrivateConditionalCache(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	if err != nil {
		t.Fatal(err)
	}
	var downloads atomic.Int32
	cache, err := artwork.New(t.Context(), artwork.Options{Root: t.TempDir(), Limit: 4 << 20, Now: time.Now, Fetch: func(context.Context, string) ([]byte, error) { downloads.Add(1); return data, nil }})
	if err != nil {
		t.Fatal(err)
	}
	f := testAccounts(t, "none", "http://example.com")
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Artwork: cache}})
	if err != nil {
		t.Fatal(err)
	}
	local := cache.URL("https://media-secure-v2.api.yotoplay.com/icons/abcdefgh", "")
	w := f.request(t, "GET", local, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/gif" || !bytes.Equal(w.Body.Bytes(), data) || !strings.Contains(w.Header().Get("Cache-Control"), "private") || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("cache changed file or exposed a public cache")
	}
	request := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com"+local, nil)
	request.Header.Set("If-None-Match", w.Header().Get("ETag"))
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	w = httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, request)
	if w.Code != 304 || downloads.Load() != 1 {
		t.Fatal("conditional hit redownloaded image")
	}
	if w := f.request(t, "GET", "/api/v1/artwork/"+strings.Repeat("a", 64), ""); w.Code != 404 || downloads.Load() != 1 {
		t.Fatal("unregistered key contacted provider")
	}
}

func TestArtworkEndpointsRequireAdministrator(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	for _, path := range []string{"/api/v1/artwork/status", "/api/v1/artwork/" + strings.Repeat("a", 64)} {
		if w := f.request(t, "GET", path, ""); w.Code != 401 {
			t.Fatal("private artwork bypassed dashboard login")
		}
	}
}
