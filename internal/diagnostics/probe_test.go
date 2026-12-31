package diagnostics

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestResolverConfigRejectsUnsafeDestinations(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.1", "100.64.0.1", "224.0.0.1", "192.0.2.1", "::1", "fd00::1", "fe80::1", "2001:db8::1", "::ffff:127.0.0.1", "4000::1", "https://8.8.8.8", "8.8.8.8:53", "example.com"} {
		cfg := DefaultConfig()
		cfg.Resolvers = []string{host}
		if cfg.Validate() == nil {
			t.Errorf("accepted %s", host)
		}
	}
	for _, minutes := range []int{-1, 0, 4, 1441} {
		cfg := DefaultConfig()
		cfg.IntervalMinutes = minutes
		if cfg.Validate() == nil {
			t.Errorf("accepted interval %d", minutes)
		}
	}
	cfg := DefaultConfig()
	cfg.Resolvers = append(cfg.Resolvers, "1.1.1.1")
	if cfg.Validate() == nil {
		t.Fatal("duplicate accepted")
	}
	cfg = DefaultConfig()
	cfg.Resolvers = append(cfg.Resolvers, "2606:4700:4700::1111")
	if cfg.Validate() != nil {
		t.Fatal("public IPv6 rejected")
	}
}

func TestProbeValidatesDNSBeforeDialAndHonorsAdmission(t *testing.T) {
	calls := 0
	n := Network{Admit: func(context.Context) error { return nil },
		Lookup: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}, {IP: net.ParseIP("127.0.0.1")}}, nil
		},
		Dial: func(context.Context, string, string) (net.Conn, error) {
			calls++
			return nil, errors.New("private credential-bearing error")
		}}
	target := Target{Kind: "broker", Host: "example.com"}
	if n.Probe(t.Context(), target) != "blocked" || calls != 0 {
		t.Fatal("unsafe DNS reached dial")
	}
	n.Lookup = func(context.Context, string) ([]net.IPAddr, error) { return nil, errors.New("private DNS details") }
	if n.Probe(t.Context(), target) != "dns_failed" {
		t.Fatal("bad DNS outcome")
	}
	n.Admit = func(context.Context) error { return errors.New("private budget details") }
	if n.Probe(t.Context(), target) != "deferred" || calls != 0 {
		t.Fatal("admission bypass")
	}
}

func TestTLSProbeUsesValidatedLiteralAndSNIWithoutHTTP(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	dialer := &net.Dialer{Timeout: time.Second}
	n := Network{Roots: roots, Admit: func(context.Context) error { return nil },
		Lookup: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
		},
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "8.8.8.8:443" {
				t.Errorf("dial used unvalidated name: %s", address)
			}
			return dialer.DialContext(ctx, network, srv.Listener.Addr().String())
		}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if got := n.Probe(ctx, Target{Kind: "broker", Host: "example.com"}); got != "reachable" {
		t.Fatalf("TLS probe: %s", got)
	}
	if requests.Load() != 0 {
		t.Fatal("probe sent HTTP/application traffic")
	}
	// An unavailable first public address must not mask a reachable alternate.
	n.Lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}, {IP: net.ParseIP("8.8.8.8")}}, nil
	}
	originalDial := n.Dial
	n.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "1.1.1.1:443" {
			return nil, errors.New("unreachable")
		}
		return originalDial(ctx, network, address)
	}
	if got := n.Probe(ctx, Target{Kind: "api", Host: "example.com"}); got != "reachable" {
		t.Fatal("alternate address ignored")
	}
	if got := n.Probe(ctx, Target{Kind: "broker", Host: "wrong.example"}); got != "tls_failed" {
		t.Fatal("hostname verification bypassed")
	}
}

func TestTCPProbeHonorsDeadline(t *testing.T) {
	n := Network{Admit: func(context.Context) error { return nil },
		Lookup: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
		},
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if n.Probe(ctx, Target{Kind: "broker", Host: "example.com"}) != "tcp_failed" {
		t.Fatal("deadline reported success")
	}
}
