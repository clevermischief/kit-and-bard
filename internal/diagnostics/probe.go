package diagnostics

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/netip"
	"time"
)

// Network has injectable resolution/dialing for offline transport tests.
type Network struct {
	Roots  *x509.CertPool // nil uses system trust; tests inject their local CA.
	Lookup func(context.Context, string) ([]net.IPAddr, error)
	Dial   func(context.Context, string, string) (net.Conn, error)
	Admit  func(context.Context) error
}

func (n Network) Probe(ctx context.Context, target Target) string {
	if err := n.Admit(ctx); err != nil {
		return "deferred"
	}
	if target.Kind == "resolver" {
		return n.resolver(ctx, target.Host)
	}
	ips, err := n.Lookup(ctx, target.Host)
	if err != nil || len(ips) == 0 {
		return "dns_failed"
	}
	// Reject the complete answer if it contains any unsafe address. Dial a
	// validated literal, so another DNS lookup cannot rebind the destination.
	for _, address := range ips {
		ip, ok := netip.AddrFromSlice(address.IP)
		if !ok || address.Zone != "" || !PublicIP(ip) {
			return "blocked"
		}
	}
	status := "tcp_failed"
	for _, address := range ips[:min(len(ips), 4)] {
		limited, cancel := context.WithTimeout(ctx, 2*time.Second)
		outcome := n.connect(limited, target.Host, address.IP.String())
		cancel()
		if outcome == "reachable" {
			return outcome
		}
		if outcome == "tls_failed" {
			status = outcome
		}
		if ctx.Err() != nil {
			break
		}
	}
	return status
}

func (n Network) connect(ctx context.Context, host, ip string) string {
	conn, err := n.Dial(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return "tcp_failed"
	}
	defer conn.Close() //nolint:errcheck // Best-effort connection teardown.
	secure := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: n.Roots, MinVersion: tls.VersionTLS12})
	if err := secure.HandshakeContext(ctx); err != nil {
		return "tls_failed"
	}
	return "reachable"
}

func (n Network) resolver(ctx context.Context, host string) string {
	ip, err := netip.ParseAddr(host)
	if err != nil || !PublicIP(ip) {
		return "blocked"
	}
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return n.Dial(ctx, network, net.JoinHostPort(host, "53"))
	}}
	ips, err := r.LookupIPAddr(ctx, "api.yotoplay.com")
	if err != nil || len(ips) == 0 {
		return "resolver_failed"
	}
	return "reachable"
}
