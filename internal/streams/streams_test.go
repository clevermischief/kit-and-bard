package streams

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

// testClient reaches httptest on loopback, which NewClient always refuses.
func testClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func streamServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/radio.mp3", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("icy-name", "Invented radio")
		_, _ = w.Write(bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 2048))
	})
	mux.HandleFunc("/sniffed", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte{0xFF, 0xF1, 0x50, 0x80})
	})
	mux.HandleFunc("/list.m3u", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/x-mpegurl")
		_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:-1,Radio\nradio.mp3\n"))
	})
	mux.HandleFunc("/list.pls", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("[playlist]\nFile1=http://" + "127.0.0.1:1/never\n"))
	})
	mux.HandleFunc("/hls.m3u8", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\nseg.ts\n"))
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>not audio</html>"))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/radio.mp3", http.StatusFound) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestCheckClassifiesStreams(t *testing.T) {
	server := streamServer(t)
	for _, test := range []struct {
		path, status, reason, format string
		playlist, icy                bool
	}{
		{path: "/radio.mp3", status: "up", format: "mp3", icy: true},
		{path: "/sniffed", status: "up", format: "aac"},
		{path: "/moved", status: "up", format: "mp3", icy: true},
		{path: "/list.m3u", status: "up", format: "mp3", playlist: true, icy: true},
		{path: "/list.pls", status: "down", reason: "unreachable", playlist: true},
		{path: "/hls.m3u8", status: "unsupported", reason: "hls", format: "hls"},
		{path: "/page", status: "not_audio", reason: "not_audio"},
		{path: "/gone", status: "down", reason: "http_status"},
	} {
		got := Check(t.Context(), testClient(), server.URL+test.path)
		if got.Status != test.status || got.Reason != test.reason || got.Format != test.format || got.Playlist != test.playlist || got.ICY != test.icy {
			t.Errorf("%s: got %+v", test.path, got)
		}
	}
	if got := Check(t.Context(), testClient(), server.URL+"/list.m3u"); got.Target != server.URL+"/radio.mp3" {
		t.Fatalf("playlist target = %q", got.Target)
	}
	if got := Check(t.Context(), testClient(), "ftp://example.invalid/x"); got.Status != "down" || got.Reason != "invalid" {
		t.Fatalf("non-web address = %+v", got)
	}
}

func TestGuardedClientRefusesLoopbackAfterResolution(t *testing.T) {
	server := streamServer(t)
	got := Check(t.Context(), NewClient(true), server.URL+"/radio.mp3")
	if got.Status != "down" || got.Reason != "blocked" {
		t.Fatalf("loopback check = %+v", got)
	}
}

func TestAllowedRanges(t *testing.T) {
	for _, test := range []struct {
		ip              string
		private, public bool
	}{
		{"8.8.8.8", true, true}, {"192.168.1.20", true, false}, {"10.0.0.10", true, false}, {"100.64.1.1", true, false},
		{"127.0.0.1", false, false}, {"169.254.169.254", false, false}, {"0.1.2.3", false, false}, {"224.0.0.1", false, false},
		{"::1", false, false}, {"fe80::1", false, false}, {"::ffff:127.0.0.1", false, false}, {"fd12::1", true, false},
	} {
		ip := netip.MustParseAddr(test.ip)
		if Allowed(ip, true) != test.private || Allowed(ip, false) != test.public {
			t.Errorf("%s: private=%v public=%v", test.ip, Allowed(ip, true), Allowed(ip, false))
		}
	}
	if !HomeNetwork("192.168.1.5") || !HomeNetwork("nas.local") || HomeNetwork("radio.example.com") {
		t.Fatal("home network detection")
	}
}

func TestPlaylistTargets(t *testing.T) {
	if got := PlaylistTarget([]byte(string(rune(0xFEFF))+"[playlist]\nTitle1=x\nFile1=https://radio.example/a\n"), "https://radio.example/l.pls"); got != "https://radio.example/a" {
		t.Fatalf("pls = %q", got)
	}
	if got := PlaylistTarget([]byte("#EXTM3U\nstream/b.mp3\n"), "https://radio.example/lists/l.m3u"); got != "https://radio.example/lists/stream/b.mp3" {
		t.Fatalf("relative m3u = %q", got)
	}
	if got := PlaylistTarget([]byte("not a playlist entry\n"), "https://radio.example/l.m3u"); got != "" {
		t.Fatalf("plain text = %q", got)
	}
}

func TestIconAcceptsRasterOnlyAndCaches(t *testing.T) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); _, _ = w.Write(buffer.Bytes()) })
	mux.HandleFunc("/icon.svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	now := time.Unix(1800000000, 0)
	service := New(Options{Client: testClient(), Now: func() time.Time { return now }})
	for range 3 {
		data, kind, err := service.Icon(t.Context(), "card|1|1", server.URL+"/icon.png")
		if err != nil || kind != "image/png" || !bytes.Equal(data, buffer.Bytes()) {
			t.Fatalf("icon = %q %v", kind, err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("icon fetched %d times", hits.Load())
	}
	if _, _, err := service.Icon(t.Context(), "card|1|2", server.URL+"/icon.svg"); !errors.Is(err, ErrNotImage) {
		t.Fatal("SVG icon accepted", err)
	}
	now = now.Add(5 * time.Second)
	if _, _, err := service.FreshIcon(t.Context(), "card|1|1", server.URL+"/icon.png", true); err != nil || hits.Load() != 1 {
		t.Fatalf("fresh within ten seconds fetched again: %d %v", hits.Load(), err)
	}
	now = now.Add(10 * time.Second)
	if _, _, err := service.FreshIcon(t.Context(), "card|1|1", server.URL+"/icon.png", true); err != nil || hits.Load() != 2 {
		t.Fatalf("fresh after ten seconds: %d %v", hits.Load(), err)
	}
	if _, _, err := service.Icon(t.Context(), "card|1|3", server.URL+"/missing.png"); !errors.Is(err, ErrIconUnavailable) {
		t.Fatal("missing icon", err)
	}
}

func TestServiceCachesAndSharesChecks(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			hits.Add(1)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3"))
	}))
	defer server.Close()
	now := time.Unix(1800000000, 0)
	service := New(Options{Client: testClient(), Now: func() time.Time { return now }})
	first := service.Check(context.Background(), server.URL, false)
	again := service.Check(context.Background(), server.URL, true)
	if first.Status != "up" || again.CheckedAt != first.CheckedAt || hits.Load() != 1 {
		t.Fatalf("recent fresh check was not reused: %+v %+v %d", first, again, hits.Load())
	}
	now = now.Add(time.Minute)
	if service.Check(context.Background(), server.URL, true); hits.Load() != 2 {
		t.Fatal("fresh check after ten seconds did not fetch again")
	}
	now = now.Add(6 * time.Minute)
	if service.Check(context.Background(), server.URL, false); hits.Load() != 3 {
		t.Fatal("expired check was reused")
	}
}

func TestSummaryUsesLastResultsWithoutFetching(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			hits.Add(1)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3"))
	}))
	defer server.Close()
	now := time.Unix(1800000000, 0)
	service := New(Options{Client: testClient(), Now: func() time.Time { return now }})
	cards := Cards{Service: service, Sources: func(context.Context, string) (yoto.CardSources, error) {
		return yoto.CardSources{{"c1", "t1"}: {Stream: true, URL: server.URL + "/a"}, {"c1", "t2"}: {Stream: true, URL: server.URL + "/b"}}, nil
	}}
	refs := []Ref{{"CardA", "c1", "t1"}, {"CardA", "c1", "t2"}, {"CardA", "c1", "t3"}}
	if got := cards.Summary(t.Context(), refs, false); got[0].Known || got[1].Known || hits.Load() != 0 {
		t.Fatal("summary without check fetched or invented results")
	}
	got := cards.Summary(t.Context(), refs, true)
	if !got[0].Known || got[0].Status.Status != "up" || !got[1].Known || got[2].Known || hits.Load() != 2 || got[0].Target != "" {
		t.Fatalf("check all = %+v", got)
	}
	now = now.Add(time.Hour)
	if got := cards.Summary(t.Context(), refs, false); !got[0].Known || hits.Load() != 2 {
		t.Fatal("last result lost after the cache expired")
	}
}
