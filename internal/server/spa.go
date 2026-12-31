package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// Boot is the payload injected into index.html as <script id="__KB_BOOT__"> so the first frame
// renders without an API round-trip. Mirrors web/src/lib/boot.ts.
type Boot struct {
	Modules        []string          `json:"modules,omitempty"`
	ModuleVersions map[string]string `json:"module_versions,omitempty"`
	Edition        string            `json:"edition"`
	Version        string            `json:"version"`
	SourceURL      string            `json:"source_url,omitempty"`
	License        string            `json:"license,omitempty"`
}

var themeScriptPattern = regexp.MustCompile(`<script id="kb-theme">(.*?)</script>`)

const bootPlaceholder = `<script id="__KB_BOOT__" type="application/json">{}</script>`

const notBuiltPage = "The web app is not built. Run `scripts/npm.sh run build`, then rebuild the server.\n"

// spa serves the embedded PWA: hashed assets cached forever, every other path gets index.html
// so client-side routes work.
type spa struct {
	files  fs.FS
	assets http.Handler
	index  []byte // rendered with the boot payload
	csp    string
	// jukebox is the jukebox page, served by its own route with its own policy.
	jukebox []byte
}

// newSPA renders index.html once at startup. A missing index.html (frontend not built) gives a
// spa that answers 503 rather than an error, so the API still runs in development.
func newSPA(files fs.FS, boot Boot) (*spa, error) {
	s := &spa{files: files, assets: http.FileServerFS(files)}
	raw, err := fs.ReadFile(files, "index.html")
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read index.html: %w", err)
	}
	theme := themeScriptPattern.FindSubmatch(raw)
	if theme == nil {
		return nil, errors.New(`index.html: missing <script id="kb-theme">`)
	}
	if !bytes.Contains(raw, []byte(bootPlaceholder)) {
		return nil, errors.New("index.html: missing __KB_BOOT__ placeholder")
	}
	// json.Marshal escapes <, > and &, so the payload cannot close the script element.
	payload, err := json.Marshal(boot)
	if err != nil {
		return nil, fmt.Errorf("encode boot payload: %w", err)
	}
	filled := bytes.Replace([]byte(bootPlaceholder), []byte("{}"), payload, 1)
	s.index = bytes.Replace(raw, []byte(bootPlaceholder), filled, 1)
	s.csp = cspFor(string(theme[1]))
	if s.jukebox, err = fs.ReadFile(files, jukeboxPageFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", jukeboxPageFile, err)
	}
	return s, nil
}

func (s *spa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.index == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(notBuiltPage))
		return
	}
	p := path.Clean("/" + r.URL.Path)
	scanner := r.URL.Path == "/scan-cards"
	if scanner {
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
	}
	// Studio's own page may ask for the microphone, for a recording the parent starts.
	// No other page may, so the page loads again there before it records.
	if r.URL.Path == "/studio" {
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=()")
	}
	if p == "/" || p == "/index.html" || path.Ext(p) == "" {
		s.serveIndex(w, scanner)
		return
	}
	if p == "/docs/jukebox-api.html" { // the jukebox API became the Herald API
		http.Redirect(w, r, "/docs/api.html", http.StatusMovedPermanently)
		return
	}
	if _, err := fs.Stat(s.files, p[1:]); err != nil || (p == "/"+jukeboxPageFile || p == "/review-renderer.html") {
		http.NotFound(w, r)
		return
	}
	switch {
	case path.Dir(p) == "/assets":
		// Vite puts a content hash in every asset name.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case p == "/docs/api.html":
		w.Header().Set("Content-Security-Policy", cspFor())
		w.Header().Set("Cache-Control", "no-cache")
	case p == "/sw.js":
		// The service worker keeps a fixed name, so browsers must check it for updates.
		w.Header().Set("Cache-Control", "no-cache")
	case path.Base(p) == "manifest.json":
		// The app manifest: its own media type, and checked again like the page.
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Header().Set("Cache-Control", "no-cache")
	}
	s.assets.ServeHTTP(w, r)
}

func (s *spa) serveIndex(w http.ResponseWriter, allowWasm bool) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	csp := s.csp
	if allowWasm {
		// Scoped strictly to /scan-cards for the on-device card-scan WASM module.
		csp = strings.Replace(csp, "script-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", 1)
	}
	h.Set("Content-Security-Policy", csp)
	_, _ = w.Write(s.index)
}
