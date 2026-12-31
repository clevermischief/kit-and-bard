// Package streams checks card stream addresses and fetches web-address icons
// from the server. Addresses come from saved card bodies, or from a
// Studio builder POST behind the request protections; every connection
// is checked after DNS resolution.
package streams

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// UserAgent identifies the check to stream hosts.
const UserAgent = "Mozilla/5.0 (KitAndBard Stream Check)"

var errBlocked = errors.New("destination not allowed")

// Blocked reports whether a request failed because its destination is one this server
// never calls, and not because the site could not be reached.
func Blocked(err error) bool { return errors.Is(err, errBlocked) }

// NewClient returns the UntrustedProbeClient. Home-network addresses are allowed
// for a self-hosted install; loopback, link-local, metadata, multicast and
// unspecified addresses never are. Redirects are followed by the caller.
func NewClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return errBlocked
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !Allowed(ip, allowPrivate) {
			return errBlocked
		}
		return nil
	}}
	transport := &http.Transport{
		Proxy: nil, DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, DisableCompression: true,
	}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Allowed reports whether a resolved address may be contacted.
func Allowed(ip netip.Addr, allowPrivate bool) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return false
	}
	for _, blocked := range []string{"0.0.0.0/8", "169.254.0.0/16", "fe80::/10", "240.0.0.0/4", "255.255.255.255/32", "fd00:ec2::254/128"} {
		if netip.MustParsePrefix(blocked).Contains(ip) {
			return false
		}
	}
	if allowPrivate {
		return true
	}
	return !ip.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// HomeNetwork reports whether a host is a private or local name.
func HomeNetwork(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
	}
	for _, suffix := range []string{".local", ".lan", ".home", ".internal", ".home.arpa"} {
		if len(host) > len(suffix) && host[len(host)-len(suffix):] == suffix {
			return true
		}
	}
	return false
}

// NewImportClient defaults to the public transport. A single explicit home
// source can select the separate private pool, never via an internet response.
func NewImportClient() *http.Client {
	public := NewClient(false)
	public.Transport = &importTransport{RoundTripper: public.Transport, home: NewClient(true)}
	return public
}

type importTransport struct {
	http.RoundTripper
	home *http.Client
}

func (t *importTransport) CloseIdleConnections() {
	if idle, ok := t.RoundTripper.(interface{ CloseIdleConnections() }); ok {
		idle.CloseIdleConnections()
	}
	t.home.CloseIdleConnections()
}

// SourceClient pins the whole request chain to the original LAN host. Even a
// public-looking name resolving to a private IP goes through the public pool.
func SourceClient(client *http.Client, raw string) *http.Client {
	tr, ok := client.Transport.(*importTransport)
	if !ok {
		return client
	}
	u, err := url.Parse(raw)
	if err != nil || !HomeNetwork(strings.ToLower(u.Hostname())) {
		return client
	}
	scoped := *client
	scoped.Transport = homeSource{host: u.Hostname(), home: tr.home.Transport, public: tr.RoundTripper}
	return &scoped
}

type homeSource struct {
	host         string
	home, public http.RoundTripper
}

func (s homeSource) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.EqualFold(req.URL.Hostname(), s.host) {
		return s.home.RoundTrip(req)
	}
	return s.public.RoundTrip(req)
}
