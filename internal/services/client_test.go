package services

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientIsItsOwnAndBounded(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.invalid:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid:3128")
	client := NewClient()
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport == http.DefaultTransport || transport.Proxy != nil {
		t.Fatal("the client uses a proxy or the shared transport")
	}
	if client.Timeout != 15*time.Second || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 || transport.TLSHandshakeTimeout != 5*time.Second {
		t.Fatal("timeouts or TLS floor", client.Timeout, transport.TLSClientConfig.MinVersion)
	}
	if err := client.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Fatal("a redirect would be followed", err)
	}
}

func TestOnlyHomeAndPublicAddressesAreCalled(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "::1", "192.168.1.10", "10.0.0.5", "172.16.4.4", "100.64.0.1", "fd12:3456::1", "::ffff:192.168.1.10", "93.184.216.34"} {
		if !allowedAddress(netip.MustParseAddr(address)) {
			t.Error("refused", address)
		}
	}
	for _, address := range []string{"0.0.0.0", "::", "0.1.2.3", "169.254.169.254", "169.254.0.1", "fe80::1", "fe80::1%eth0", "::ffff:169.254.169.254",
		"224.0.0.1", "239.255.255.250", "ff02::1", "ff05::2", "255.255.255.255", "240.0.0.1", "fd00:ec2::254", "100.100.100.200"} {
		if allowedAddress(netip.MustParseAddr(address)) {
			t.Error("allowed", address)
		}
	}
	if allowedAddress(netip.Addr{}) {
		t.Error("allowed no address")
	}
	// The check runs on the address being dialled, so no request leaves for a refused one.
	_, _, err := testCatalog().do(t.Context(), testTarget(t, "http://169.254.169.254/latest", standInKey), call{method: http.MethodGet, segments: []string{"connection"}})
	if !failed(err, FailAddress) {
		t.Fatal(err)
	}
}

func TestAddressRules(t *testing.T) {
	for raw, want := range map[string]string{
		"http://192.168.1.10:7461/apps/v1":   "http://192.168.1.10:7461/apps/v1",
		" https://Audio.Example/apps/v1/// ": "https://audio.example/apps/v1",
		"HTTP://audio.example":               "http://audio.example",
		"http://[fd12::1]:8080/a%20b/":       "http://[fd12::1]:8080/a%20b",
	} {
		at, err := parseBase(raw)
		if err != nil || at.String() != want {
			t.Errorf("%q: %q %v", raw, at.String(), err)
		}
	}
	long := "http://audio.example/" + strings.Repeat("a", 512)
	for _, raw := range []string{"", "audio.example", "ftp://audio.example", "file:///etc/passwd", "http://", "http:///apps", "http://user:pass@audio.example", "http://user@audio.example",
		"http://audio.example/apps?x=1", "http://audio.example/apps?", "http://audio.example/apps#part", "http://audio.example/apps#", "http://audio.example/a b",
		"http://audio.example/a/../b", "http://audio.example/%2e%2e/b", "http://audio.example/./b", "http://audio.example\\apps", "http://audio.example:", "http://audio.example:port",
		"http://audio.example/\x00", "mailto:parent@example.com", long} {
		if at, err := parseBase(raw); err != ErrInvalid {
			t.Errorf("%q accepted as %q", raw, at.String())
		}
	}
	if at, _ := parseBase("https://Audio.Example:8443/apps"); at.host != "audio.example:8443" || at.origin != "https://audio.example:8443" {
		t.Fatal(at)
	}
}

func TestEveryCallStaysUnderTheSavedBase(t *testing.T) {
	at := testTarget(t, "http://audio.example/apps/v1", standInKey).base
	if got, err := at.address(nil, "items", "item-17", "streams"); err != nil || got != "http://audio.example/apps/v1/items/item-17/streams" {
		t.Fatal(got, err)
	}
	for _, id := range []string{"", ".", "..", "a/b", "a?b", "a#b", "a%2fb", "a b", "ä", "a\\b", "@evil.example", strings.Repeat("a", 129)} {
		if got, err := at.address(nil, "items", id); err != ErrInvalid {
			t.Errorf("id %q made %q", id, got)
		}
	}
	if !validID(strings.Repeat("a", 128)) || !validID("A-z0.9_~") {
		t.Fatal("a contract id refused")
	}
}

// A service that sends the caller elsewhere fails, and the key never follows.
func TestRedirectIsRefusedAndTheKeyStaysHome(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere.Add(1)
		t.Error("the redirect was followed, carrying", r.Header.Get("Authorization"))
	}))
	defer other.Close()
	for _, status := range []int{301, 302, 303, 307, 308} {
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", other.URL+"/connection")
			w.WriteHeader(status)
		}))
		c, at := testCatalog(), testTarget(t, origin.URL, standInKey)
		if _, err := c.connection(t.Context(), at); !failed(err, FailRedirect) {
			t.Fatal(status, err)
		}
		if _, err := c.streams(t.Context(), at, "item-17", StreamRequest{}); !failed(err, FailRedirect) {
			t.Fatal(status, err)
		}
		origin.Close()
	}
	if elsewhere.Load() != 0 {
		t.Fatal("another origin was called")
	}
}

// Nothing a service answers can point a later call at another origin: a cursor is only
// ever a query value on the saved base.
func TestBearerGoesOnlyToTheBaseOrigin(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	var mu sync.Mutex
	var paths []string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") != "" {
			_, _ = fmt.Fprint(w, `{"items":[],"next_cursor":null}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"items":[{"id":"a","title":"A","availability":"available","layouts":["single"]}],"next_cursor":%q}`, other.URL+"/items?cursor=2")
	}))
	defer origin.Close()
	list, err := testCatalog().items(t.Context(), testTarget(t, origin.URL+"/base", standInKey), ItemFilter{})
	mu.Lock()
	defer mu.Unlock()
	if err != nil || len(list.Items) != 1 || len(paths) != 2 {
		t.Fatal(list, err, paths)
	}
	for _, seen := range paths {
		if seen != "/base/items Bearer "+standInKey {
			t.Fatal("call left the base path or lost its key:", seen)
		}
	}
	if elsewhere.Load() != 0 {
		t.Fatal("the key went to another origin")
	}
	// A request whose address is not on the saved origin is not sent at all.
	moved := testTarget(t, origin.URL, standInKey)
	moved.base.origin = other.URL
	moved.base.path = "@" + strings.TrimPrefix(origin.URL, "http://")
	if _, _, err := testCatalog().do(t.Context(), moved, call{method: http.MethodGet, segments: []string{"connection"}}); err != ErrInvalid || elsewhere.Load() != 0 {
		t.Fatal("a call was made off the saved origin", err)
	}
}

func answer(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	}
}

func TestOversizeAndNonJSONAnswersAreRefused(t *testing.T) {
	big := append([]byte(`{"sources":[],"pad":"`), bytes.Repeat([]byte("x"), maxJSON)...)
	big = append(big, `"}`...)
	chunked := func(w http.ResponseWriter, _ *http.Request) { // no Content-Length: the read itself is bounded
		w.Header().Set("Content-Type", "application/json")
		for range 5 {
			_, _ = w.Write(bytes.Repeat([]byte(" "), 1<<20))
			w.(http.Flusher).Flush()
		}
	}
	for name, test := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"declared too large": {answer("application/json", big), FailTooLarge},
		"streamed too large": {chunked, FailTooLarge},
		"a web page":         {answer("text/html; charset=utf-8", []byte("<html>sign in</html>")), FailAnswer},
		"no type": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header()["Content-Type"] = nil
			_, _ = w.Write([]byte(`{"sources":[]}`))
		}, FailAnswer},
		"json sent as text": {answer("text/plain; charset=utf-8", []byte(`{"sources":[]}`)), FailAnswer},
		"json in name only": {answer("application/json", []byte("<html>")), FailAnswer},
		"wrong shape":       {answer("application/json", []byte(`{"sources":"none"}`)), FailAnswer},
		"server error":      {func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "stack trace with secrets", 500) }, FailUnavailable},
		"teapot":            {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(418) }, FailAnswer},
	} {
		server := httptest.NewServer(test.handler)
		_, err := testCatalog().sources(t.Context(), testTarget(t, server.URL, standInKey))
		server.Close()
		if !failed(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && (strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "secrets")) {
			t.Errorf("%s: the failure carries the address or the service's words: %v", name, err)
		}
	}
}

// png is a real 1x1 PNG, so its bytes are what its type says.
var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xdc\xccY\xe7\x00\x00\x00\x00IEND\xaeB`\x82")

func TestPicturesAreOfThreeTypesAndBounded(t *testing.T) {
	jpeg := append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), bytes.Repeat([]byte{0}, 32)...)
	for name, test := range map[string]struct {
		contentType string
		body        []byte
		want        string // "" for a picture that is passed on
	}{
		"png":             {"image/png", png, ""},
		"jpeg":            {"image/jpeg", jpeg, ""},
		"gif":             {"image/gif", []byte("GIF89a"), FailAnswer},
		"svg":             {"image/svg+xml", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>"), FailAnswer},
		"page as png":     {"image/png", []byte("<html><script>alert(1)</script></html>"), FailAnswer},
		"jpeg called png": {"image/png", jpeg, FailAnswer},
		"json":            {"application/json", []byte(`{"error":"not_found"}`), FailAnswer},
		"too large":       {"image/png", append(bytes.Clone(png), bytes.Repeat([]byte{0}, maxImage)...), FailTooLarge},
	} {
		server := httptest.NewServer(answer(test.contentType, test.body))
		image, err := testCatalog().picture(t.Context(), testTarget(t, server.URL, standInKey), "items", "item-17", "cover")
		server.Close()
		if test.want == "" && (err != nil || image.ContentType != test.contentType || !bytes.Equal(image.Data, test.body)) {
			t.Errorf("%s: %v", name, err)
		}
		if test.want != "" && !failed(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
