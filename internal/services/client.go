package services

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

const (
	dialTimeout = 5 * time.Second
	callTimeout = 15 * time.Second
	userAgent   = "KitAndBard (connected services)"
)

var errAddress = errors.New("destination not allowed")

// NewClient returns the client that calls connected services, and nothing else: no
// proxy, no redirect followed, TLS 1.2 or newer, 5 seconds to connect and 15 for a whole
// call. Each connection is checked after the name is resolved, so a name cannot lead to an
// address this server never calls.
func NewClient() *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return errAddress
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !allowedAddress(ip) {
			return errAddress
		}
		return nil
	}}
	transport := &http.Transport{
		Proxy: nil, DialContext: dialer.DialContext, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: dialTimeout, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, DisableCompression: true,
	}
	return &http.Client{Transport: transport, Timeout: callTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// allowedAddress reports whether a resolved address may be called. A service a parent
// connected is a home service, so home-network, carrier-shared and this machine's own
// addresses are allowed (it may run beside Kit & Bard). Never called: the unspecified
// address, link-local addresses (169.254.0.0/16 and fe80::/10, where cloud metadata
// lives), the metadata addresses outside those ranges, multicast, broadcast and reserved
// space.
func allowedAddress(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, refused := range []string{"0.0.0.0/8", "169.254.0.0/16", "fe80::/10", "240.0.0.0/4",
		"100.100.100.200/32", "192.0.0.192/32", "fd00:ec2::254/128"} {
		if netip.MustParsePrefix(refused).Contains(ip) {
			return false
		}
	}
	return true
}
