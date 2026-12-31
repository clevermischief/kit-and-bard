package diagnostics

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// addressServer serves the trace page with a certificate for AddressHost
// itself, as the real one does.
func addressServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "address test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP(AddressHost)}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return srv, roots
}

func addressNetwork(t *testing.T, srv *httptest.Server, roots *x509.CertPool) Network {
	dialer := &net.Dialer{Timeout: time.Second}
	return Network{Roots: roots, Admit: func(context.Context) error { return nil },
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "1.1.1.1:443" {
				t.Errorf("address check dialled %s", address)
			}
			return dialer.DialContext(ctx, network, srv.Listener.Addr().String())
		}}
}

func TestAddressReadsTheTracePage(t *testing.T) {
	srv, roots := addressServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/trace" || r.Header.Get("Authorization") != "" || r.Host != AddressHost {
			t.Errorf("unexpected request %s %q", r.URL.Path, r.Host)
		}
		_, _ = w.Write([]byte("fl=1\nh=1.1.1.1\nip=8.8.4.4\nts=1\n"))
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	status, address := addressNetwork(t, srv, roots).Address(ctx)
	if status != "reachable" || address.String() != "8.8.4.4" {
		t.Fatalf("got %s %v", status, address)
	}
}

func TestAddressOutcomes(t *testing.T) {
	private, roots := addressServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ip=10.0.0.7\n")) })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if status, address := addressNetwork(t, private, roots).Address(ctx); status != "reachable" || address.IsValid() {
		t.Fatal("a private address was reported")
	}
	failing, roots := addressServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	if status, _ := addressNetwork(t, failing, roots).Address(ctx); status != "http_failed" {
		t.Fatalf("server error: %s", status)
	}
	if status, _ := addressNetwork(t, failing, x509.NewCertPool()).Address(ctx); status != "tls_failed" {
		t.Fatalf("untrusted certificate: %s", status)
	}
	n := addressNetwork(t, failing, roots)
	n.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("private details") }
	if status, _ := n.Address(ctx); status != "tcp_failed" {
		t.Fatalf("dial failure: %s", status)
	}
	n.Admit = func(context.Context) error { return errors.New("budget") }
	if status, _ := n.Address(ctx); status != "deferred" {
		t.Fatalf("admission: %s", status)
	}
}

func TestTraceAddressParsing(t *testing.T) {
	for body, want := range map[string]string{
		"ip=2606:4700::1111\n": "2606:4700::1111",
		"ip=::ffff:8.8.8.8\n":  "8.8.8.8",
		"ip=192.168.1.4\n":     "invalid IP",
		"ip=not-an-address\n":  "invalid IP",
		"h=1.1.1.1\n":          "invalid IP",
	} {
		if got := traceAddress(body).String(); got != want {
			t.Errorf("%q: got %s, want %s", body, got, want)
		}
	}
}
