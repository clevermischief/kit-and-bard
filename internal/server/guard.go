package server

import (
	"context"
	"errors"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// SecurityOptions lists trusted request hosts explicitly; forwarded headers are
// never used to authorize a request. PublicURL supplies the canonical origin.
// PublicAliases are further origins a reverse proxy serves the same instance under,
// such as a second hostname; each one's host is trusted too.
//
// TrustedProxies lists the addresses or CIDR ranges of reverse proxies whose
// X-Forwarded-For names the real client. It is used only to record which
// device used an API key and to throttle wrong keys per device, never to authorize.
// Loopback is always trusted.
type SecurityOptions struct {
	PublicURL      string
	PublicHosts    []string
	PublicAliases  []string
	TrustedProxies []string
}

// dashboardAPIPrefix is the dashboard's own API, for Kit & Bard's pages only.
const dashboardAPIPrefix = "/api/v1/"

type requestGuard struct {
	origin       string            // canonical, from PublicURL
	origins      map[string]string // proxied origin -> the Host it arrives with
	lanHTTPHosts map[string]bool   // explicit plain-HTTP non-loopback private-LAN hosts
	hosts        map[string]bool
	proxies      []netip.Prefix
}

func newGuard(opts SecurityOptions) (*requestGuard, error) {
	if opts.PublicURL == "" {
		opts.PublicURL = "http://localhost:8080"
	}
	g := &requestGuard{origins: make(map[string]string), lanHTTPHosts: make(map[string]bool), hosts: make(map[string]bool)}
	for _, raw := range append([]string{opts.PublicURL}, opts.PublicAliases...) {
		origin, host, err := publicOrigin(raw)
		if err != nil {
			return nil, err
		}
		if g.origin == "" {
			g.origin = origin
		}
		g.origins[origin] = host
		g.hosts[host] = true
		if strings.HasPrefix(origin, "http://") && isPrivateLANHost(host) {
			g.lanHTTPHosts[stripDefaultHTTPPort(host)] = true
		}
	}
	for _, raw := range append([]string{"127.0.0.1/8", "::1/128"}, opts.TrustedProxies...) {
		prefix, err := proxyPrefix(raw)
		if err != nil {
			return nil, errors.New("invalid TRUSTED_PROXIES entry")
		}
		g.proxies = append(g.proxies, prefix)
	}
	for _, host := range append([]string{"localhost", "127.0.0.1", "[::1]"}, opts.PublicHosts...) {
		name, err := hostName(host)
		if err != nil {
			return nil, errors.New("invalid PUBLIC_HOSTS entry")
		}
		g.hosts[name] = true
	}
	return g, nil
}

func publicOrigin(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", "", errors.New("PUBLIC_URL and PUBLIC_ALIASES must be HTTP(S) origins")
	}
	host, err := hostName(u.Host)
	if err != nil {
		return "", "", errors.New("PUBLIC_URL and PUBLIC_ALIASES must be HTTP(S) origins")
	}
	return strings.ToLower(u.Scheme) + "://" + host, host, nil
}

func stripDefaultHTTPPort(host string) string {
	name, port, err := net.SplitHostPort(host)
	if err == nil && port == "80" {
		if strings.Contains(name, ":") {
			return "[" + name + "]"
		}
		return name
	}
	return host
}

// isPrivateLANHost reports whether host is a non-loopback private IP or LAN hostname
// eligible for plain-HTTP browser access when explicitly configured in PUBLIC_URL.
func isPrivateLANHost(raw string) bool {
	host := raw
	if name, _, err := net.SplitHostPort(raw); err == nil {
		host = name
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(host), "[]"), "."))
	if host == "" || host == "localhost" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
	}
	if !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".home", ".home.arpa", ".internal"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func (g *requestGuard) isLANHTTPRequest(r *http.Request) bool {
	if r.TLS != nil || len(g.lanHTTPHosts) == 0 {
		return false
	}
	host, err := hostName(r.Host)
	return err == nil && g.lanHTTPHosts[stripDefaultHTTPPort(host)]
}

func hostName(raw string) (string, error) {
	u, err := url.Parse("http://" + raw)
	if err != nil || u.User != nil || u.Host != raw || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid host")
	}
	name := strings.ToLower(u.Hostname())
	if name == "" || strings.ContainsAny(name, " *%\\\t\r\n") {
		return "", errors.New("invalid hostname")
	}
	if port := u.Port(); port != "" {
		return net.JoinHostPort(name, port), nil
	}
	return name, nil
}

func (g *requestGuard) trustedHost(raw string) bool {
	name, err := hostName(raw)
	if err != nil {
		return false
	}
	u, _ := url.Parse("http://" + raw)
	return g.hosts[name] || g.hosts[strings.ToLower(u.Hostname())]
}

func (g *requestGuard) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.trustedHost(r.Host) {
			apiError(w, http.StatusMisdirectedRequest, "untrusted_host")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit(r.URL.Path))
		r = r.WithContext(context.WithValue(r.Context(), clientKey{}, g.clientAddress(r)))
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/yoto/callback" {
			w.Header().Set("Cache-Control", "no-store")
		}
		if !g.allowMethod(w, r) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *requestGuard) allowMutation(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodPost && r.URL.Path == studioMediaUpload {
		if !fileBody(w, r) {
			return false
		}
	} else if !jsonBody(w, r) {
		return false
	}
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" && site != "none" {
		apiError(w, http.StatusForbidden, "cross_origin_request")
		return false
	}
	if g.sameOrigin(r, r.Header.Get("Origin")) {
		return true
	}
	apiError(w, http.StatusForbidden, "cross_origin_request")
	return false
}

// studioMediaUpload takes a Studio file as it is, not as JSON.
const studioMediaUpload = "/api/v1/studio/media"

// fileBody admits a file sent as it is with a type a cross-site form cannot send without
// asking first (a CORS preflight, which this server never grants), so the same-origin
// protection holds as it does for JSON.
func fileBody(w http.ResponseWriter, r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case err != nil, media == "text/plain", media == "multipart/form-data", media == "application/x-www-form-urlencoded":
		apiError(w, http.StatusUnsupportedMediaType, "file_type_required")
		return false
	}
	return true
}

func jsonBody(w http.ResponseWriter, r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		apiError(w, http.StatusUnsupportedMediaType, "json_required")
		return false
	}
	return true
}

// allowDashboard admits a dashboard API request only from Kit & Bard's own pages:
// a browser marks those Sec-Fetch-Site same-origin, or none for an address the parent
// opened themselves. Anything else, including scripts, needs an API key on the keyed API.
// A script can forge the header, so in no-login mode this turns callers away rather than
// locking them out; administrator login is the lock.
func (g *requestGuard) allowDashboard(w http.ResponseWriter, r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	// Browsers omit Sec-Fetch-Site on plain non-loopback HTTP origins; allow missing
	// Fetch Metadata only for explicitly configured private-LAN HTTP origins.
	lanHTTP := site == "" && g.isLANHTTPRequest(r)
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if site == "same-origin" || site == "none" || lanHTTP {
			return true
		}
	default:
		if site == "same-origin" || lanHTTP {
			return g.allowMutation(w, r)
		}
	}
	apiError(w, http.StatusForbidden, "api_key_required")
	return false
}

// allowMethod checks a request by where it goes: the dashboard API only from Kit & Bard's
// own pages, a Herald request's by its own rules, and anything else's mutations by the same-origin
// checks.
func (g *requestGuard) allowMethod(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case strings.HasPrefix(r.URL.Path, dashboardAPIPrefix):
		return g.allowDashboard(w, r)
	case r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions:
		return true
	case strings.HasPrefix(r.URL.Path, heraldPrefix):
		return allowHeraldMutation(w, r)
	}
	return g.allowMutation(w, r)
}

// allowHeraldMutation admits a Herald command from any page. Herald routes take
// their secret only from the Authorization header and set no cookies, so a cross-site page
// has no ambient credential to borrow; the route itself checks the key and its browser
// origins.
func allowHeraldMutation(w http.ResponseWriter, r *http.Request) bool {
	heraldCORS(w, r)
	if !jsonBody(w, r) {
		return false
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		apiError(w, http.StatusUnauthorized, "key_not_found")
		return false
	}
	return true
}

func (g *requestGuard) sameOrigin(r *http.Request, origin string) bool {
	origin = strings.ToLower(origin)
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if host, err := hostName(r.Host); err == nil && origin == scheme+"://"+host {
		return true
	}
	// A reverse proxy may terminate HTTPS, but only a configured origin is accepted, and
	// only with its own Host; spoofed forwarded headers cannot change this.
	host, ok := g.origins[origin]
	return ok && strings.EqualFold(r.Host, host)
}

// bodyLimit bounds a request body: 64 KiB, or enough for a full MYO draft, a moving
// icon or drawing of up to 256 KiB, or a 10 MiB GIF to convert, in base64.
func bodyLimit(path string) int64 {
	switch {
	case strings.HasPrefix(path, "/api/v1/cards/") && strings.HasSuffix(path, "/photo"):
		return 352 << 10
	case path == "/api/v1/listening/video": // At most 150 cover references and captions, no image bytes.
		return 1 << 20
	case path == "/api/v1/builder/icons/convert":
		return 14 << 20
	case path == "/api/v1/builder/covers", path == "/api/v1/builder/cover-pictures": // up to 4 MiB in base64
		return 6 << 20
	case path == studioMediaUpload: // a Studio file as it is; the media store sets each kind's own limit
		return 501 << 20
	case path == "/api/v1/builder/icons", strings.HasPrefix(path, "/api/v1/builder/drawings"):
		return 384 << 10
	case strings.HasPrefix(path, "/api/v1/builder/drafts"):
		return 320 << 10
	}
	return 64 << 10
}

func proxyPrefix(raw string) (netip.Prefix, error) {
	if strings.Contains(raw, "/") {
		prefix, err := netip.ParsePrefix(raw)
		return prefix.Masked(), err
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), nil
}

type clientKey struct{}

func (g *requestGuard) trustedProxy(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range g.proxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// clientAddress is the address of the device that sent the request. From a trusted proxy,
// X-Forwarded-For is read from the right, skipping further trusted proxies, so a client
// cannot name itself by adding an entry on the left.
func (g *requestGuard) clientAddress(r *http.Request) string {
	peer, err := netip.ParseAddr(remoteAddress(r))
	if err != nil {
		return remoteAddress(r)
	}
	peer = peer.Unmap()
	if !g.trustedProxy(peer) {
		return peer.String()
	}
	hops := []string{}
	for _, value := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(value, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return peer.String()
		}
		if hop = hop.Unmap(); !g.trustedProxy(hop) {
			return hop.String()
		}
		peer = hop
	}
	return peer.String()
}

// clientIP is the request's client address as the guard worked it out.
func clientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientKey{}).(string); ok {
		return ip
	}
	return remoteAddress(r)
}
