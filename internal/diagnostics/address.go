package diagnostics

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// AddressHost is the address check's destination: Cloudflare's resolver,
// which also serves a plain-text trace page naming the caller's public address
// over HTTPS with a certificate for the IP itself. It is dialled as a
// literal, so no DNS answer can redirect the request.
const AddressHost = "1.1.1.1"

const addressRequest = "GET /cdn-cgi/trace HTTP/1.1\r\nHost: " + AddressHost +
	"\r\nUser-Agent: kitandbard-diagnostics\r\nAccept: text/plain\r\nConnection: close\r\n\r\n"

// Address makes one bounded HTTPS request and returns "reachable" with the
// public address when the trace page answers. It sends no credentials and
// follows no redirect. The address is returned to the caller only: it is never
// logged or stored.
func (n Network) Address(ctx context.Context) (string, netip.Addr) {
	if err := n.Admit(ctx); err != nil {
		return "deferred", netip.Addr{}
	}
	conn, err := n.Dial(ctx, "tcp", net.JoinHostPort(AddressHost, "443"))
	if err != nil {
		return "tcp_failed", netip.Addr{}
	}
	defer conn.Close() //nolint:errcheck // Best-effort connection teardown.
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline) // Bounds the HTTP exchange as well as the handshake.
	}
	secure := tls.Client(conn, &tls.Config{ServerName: AddressHost, RootCAs: n.Roots, MinVersion: tls.VersionTLS12})
	if err := secure.HandshakeContext(ctx); err != nil {
		return "tls_failed", netip.Addr{}
	}
	address, ok := readTrace(secure)
	if !ok {
		return "http_failed", netip.Addr{}
	}
	return "reachable", address
}

func readTrace(conn io.ReadWriter) (netip.Addr, bool) {
	if _, err := io.WriteString(conn, addressRequest); err != nil {
		return netip.Addr{}, false
	}
	response, err := http.ReadResponse(bufio.NewReader(io.LimitReader(conn, 16<<10)), nil)
	if err != nil {
		return netip.Addr{}, false
	}
	defer response.Body.Close() //nolint:errcheck // The connection closes with it.
	if response.StatusCode != http.StatusOK {
		return netip.Addr{}, false
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<10))
	if err != nil {
		return netip.Addr{}, false
	}
	return traceAddress(string(body)), true
}

// traceAddress reads the "ip=" line. Anything but a public address is dropped:
// the page answered, so web traffic works, but no address is reported.
func traceAddress(body string) netip.Addr {
	for line := range strings.Lines(body) {
		value, found := strings.CutPrefix(strings.TrimSpace(line), "ip=")
		if !found {
			continue
		}
		address, err := netip.ParseAddr(value)
		if err != nil || !PublicIP(address) {
			return netip.Addr{}
		}
		return address.Unmap()
	}
	return netip.Addr{}
}

func (s *Service) checkAddress(ctx context.Context, previous Report) (Result, netip.Addr) {
	started := s.opts.Now()
	limited, cancel := context.WithTimeout(ctx, 5*time.Second)
	status, address := s.opts.Address(limited)
	cancel()
	finished := s.opts.Now()
	row := Result{Kind: "web", Host: s.opts.AddressHost, Status: status, CheckedAt: finished.UnixMilli(),
		LatencyMS: max(0, finished.Sub(started).Milliseconds())}
	for _, old := range previous.Results {
		if old.Kind == row.Kind && old.Host == row.Host {
			row.LastSuccessAt = old.LastSuccessAt
		}
	}
	if status != "reachable" {
		return row, netip.Addr{}
	}
	row.LastSuccessAt = row.CheckedAt
	return row, address
}

// observeAddressLocked keeps the last address seen. A round that cannot see it
// keeps the old one, and a different one records when it changed.
func (s *Service) observeAddressLocked(address netip.Addr, now time.Time) {
	if !address.IsValid() {
		return
	}
	next := address.String()
	if s.report.Address != "" && s.report.Address != next {
		s.report.AddressChangedAt = now.UnixMilli()
	}
	s.report.Address = next
}
