package server

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const themeScript = `try{document.documentElement.dataset.theme="dark"}catch(e){}`

const testIndex = `<!doctype html><html><head>
<script id="kb-theme">` + themeScript + `</script>
<script id="__KB_BOOT__" type="application/json">{}</script>
</head><body><div id="app"></div></body></html>`

func newTestServer(t *testing.T, files fstest.MapFS) *http.Server {
	t.Helper()
	srv, err := New(Options{
		Addr:     ":0",
		Logger:   slog.New(slog.DiscardHandler),
		Web:      files,
		Boot:     Boot{Edition: "community", Version: "</script><b>"},
		Security: SecurityOptions{PublicURL: "http://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func builtApp() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte(testIndex)},
		"assets/index-abc.js":  {Data: []byte("console.log(1)")},
		"manifest.webmanifest": {Data: []byte("{}")},
		"manifest.json":        {Data: []byte("{}")},
		"sw.js":                {Data: []byte("self")},
		"jukebox.html":         {Data: []byte("<!doctype html><title>Jukebox</title>")},
	}
}

func get(t *testing.T, srv *http.Server, method, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, nil))
	body, _ := io.ReadAll(rec.Body)
	return rec, string(body)
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t, builtApp())
	rec, body := get(t, srv, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK || body != `{"ok":true}` {
		t.Fatalf("got %d %s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q", ct)
	}
	if rec, _ := get(t, srv, http.MethodPost, "/healthz"); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("POST without JSON: got %d, want 415", rec.Code)
	}
}

func TestIndexHasBootPayloadAndCSP(t *testing.T) {
	srv := newTestServer(t, builtApp())
	for _, target := range []string{"/", "/players", "/library/card/abc"} {
		rec, body := get(t, srv, http.MethodGet, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got %d", target, rec.Code)
		}
		// The version contains "</script>"; json.Marshal must escape it.
		lt, gt := `\`+"u003c", `\`+"u003e" // JSON escapes for < and >
		want := `{"edition":"community","version":"` + lt + "/script" + gt + lt + "b" + gt + `"}`
		if !strings.Contains(body, want) {
			t.Errorf("%s: boot payload missing or unescaped:\n%s", target, body)
		}
		sum := sha256.Sum256([]byte(themeScript))
		hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self' "+hash+";") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP = %q", target, csp)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: index must not be cached long", target)
		}
	}
}

func TestAssetsAreImmutableAndHeadersSet(t *testing.T) {
	srv := newTestServer(t, builtApp())
	rec, body := get(t, srv, http.MethodGet, "/assets/index-abc.js")
	if rec.Code != http.StatusOK || body != "console.log(1)" {
		t.Fatalf("got %d %q", rec.Code, body)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("Cache-Control = %q", cc)
	}
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
		if rec.Header().Get(k) != v {
			t.Errorf("%s = %q", k, rec.Header().Get(k))
		}
	}
	if rec, _ := get(t, srv, http.MethodGet, "/manifest.webmanifest"); rec.Header().Get("Cache-Control") != "" {
		t.Errorf("unhashed file must not be immutable")
	}
	if rec, _ := get(t, srv, http.MethodGet, "/manifest.json"); rec.Header().Get("Content-Type") != "application/manifest+json" || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("manifest headers: %v", rec.Header())
	}
	if rec, _ := get(t, srv, http.MethodGet, "/sw.js"); rec.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Errorf("service worker headers: %v", rec.Header())
	}
	if rec, _ := get(t, srv, http.MethodGet, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset: got %d", rec.Code)
	}
}

// Settings links to the license texts of the software the app is built from. They are files of
// the built app, so each must arrive as the text itself and never as the page.
func TestLicenseTextsAreServedAsPlainText(t *testing.T) {
	files := builtApp()
	files["legal/third-party-server.txt"] = &fstest.MapFile{Data: []byte("MIT License\n")}
	srv := newTestServer(t, files)
	rec, body := get(t, srv, http.MethodGet, "/legal/third-party-server.txt")
	if rec.Code != http.StatusOK || body != "MIT License\n" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("license text: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), body)
	}
	if rec, _ := get(t, srv, http.MethodGet, "/legal/third-party-web.txt"); rec.Code != http.StatusNotFound {
		t.Fatalf("a text the build does not hold: got %d", rec.Code)
	}
}

func TestHeraldReferenceIsASeparateDocument(t *testing.T) {
	files := builtApp()
	files["docs/api.html"] = &fstest.MapFile{Data: []byte("<title>Herald API</title>")}
	files["docs/herald-openapi.json"] = &fstest.MapFile{Data: []byte(`{"openapi":"3.1.0"}`)}
	srv := newTestServer(t, files)
	rec, body := get(t, srv, http.MethodGet, "/docs/api.html")
	if rec.Code != http.StatusOK || body != "<title>Herald API</title>" || rec.Header().Get("Content-Security-Policy") != cspFor() {
		t.Fatalf("reference response: %d %s", rec.Code, body)
	}
	// The jukebox reference became the Herald reference; old links still land there.
	if rec, _ := get(t, srv, http.MethodGet, "/docs/jukebox-api.html"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/docs/api.html" {
		t.Fatal("old reference address", rec.Code, rec.Header().Get("Location"))
	}
	rec, body = get(t, srv, http.MethodGet, "/docs/herald-openapi.json")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || body != `{"openapi":"3.1.0"}` {
		t.Fatalf("OpenAPI response: %d %s", rec.Code, body)
	}
}

// The camera is allowed on the scanner's own document alone, and the microphone on Studio's
// alone. Every other answer, the app's other pages and its files included, allows
// neither, and no answer allows both.
func TestCameraPolicyOnlyOnScannerDocument(t *testing.T) {
	srv := newTestServer(t, builtApp())
	for _, target := range []string{"/scan-cards", "/", "/scan-cards/", "/assets/index-abc.js", "/studio", "/studio?draft=7", "/studio/",
		"/studio/record", "/library", "/settings", "/pixel", "/api/v1/builder/drafts"} {
		rec, _ := get(t, srv, http.MethodGet, target)
		camera, microphone := "camera=()", "microphone=()"
		if target == "/scan-cards" {
			camera = "camera=(self)"
		}
		if target == "/studio" || target == "/studio?draft=7" {
			microphone = "microphone=(self)"
		}
		if got := rec.Header().Get("Permissions-Policy"); got != camera+", "+microphone+", geolocation=()" {
			t.Errorf("%s: permissions policy %q", target, got)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		wantWasm := target == "/scan-cards"
		if strings.Contains(csp, "'wasm-unsafe-eval'") != wantWasm {
			t.Errorf("%s: wasm-unsafe-eval=%v, want %v (CSP=%q)", target, !wantWasm, wantWasm, csp)
		}
	}
}

func TestNotBuiltAnswers503(t *testing.T) {
	srv := newTestServer(t, fstest.MapFS{})
	if rec, _ := get(t, srv, http.MethodGet, "/"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", rec.Code)
	}
	if rec, _ := get(t, srv, http.MethodGet, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("healthz must work without the web app")
	}
}

func TestBrokenIndexFailsAtStartup(t *testing.T) {
	_, err := New(Options{Logger: slog.New(slog.DiscardHandler), Web: fstest.MapFS{
		"index.html": {Data: []byte("<html></html>")},
	}})
	if err == nil {
		t.Fatal("want error for index.html without theme script and boot placeholder")
	}
}

func TestServerHasTimeouts(t *testing.T) {
	srv := newTestServer(t, builtApp())
	if srv.ReadHeaderTimeout == 0 || srv.ReadTimeout == 0 || srv.WriteTimeout == 0 ||
		srv.IdleTimeout == 0 || srv.MaxHeaderBytes != 1<<16 {
		t.Fatalf("missing limits: %+v", srv)
	}
}
