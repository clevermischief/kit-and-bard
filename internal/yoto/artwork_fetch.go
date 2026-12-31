package yoto

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// SafeCacheArtworkURL narrows browser-safe origins to the actual public image
// hosts before any server request. No arbitrary URL arrives from the browser.
func SafeCacheArtworkURL(raw string) string {
	if SafeLibraryArtworkURL(raw) == "" {
		return ""
	}
	u, _ := url.Parse(raw)
	switch u.Hostname() {
	case "card-content.yotoplay.com", "media-secure-v2.api.yotoplay.com", "cdn.yoto.io":
		return u.String()
	default:
		return ""
	}
}

func FetchArtwork(ctx context.Context, client *http.Client, raw string) ([]byte, error) {
	if SafeCacheArtworkURL(raw) == "" {
		return nil, errors.New("artwork source unavailable")
	}
	for range 4 {
		data, next, err := fetchArtworkOnce(ctx, client, raw)
		if err != nil {
			return nil, err
		}
		if next == "" {
			return data, nil
		}
		base, _ := url.Parse(raw)
		location, err := url.Parse(next)
		if err != nil {
			return nil, errors.New("artwork redirect unavailable")
		}
		raw = base.ResolveReference(location).String()
		if SafeCacheArtworkURL(raw) == "" {
			return nil, errors.New("artwork redirect unavailable")
		}
	}
	return nil, errors.New("artwork redirect limit reached")
}

func fetchArtworkOnce(ctx context.Context, client *http.Client, raw string) ([]byte, string, error) {
	request, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil, "", errors.New("artwork request unavailable")
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, "", errors.New("artwork request unavailable")
	}
	defer func() { _ = response.Body.Close() }()
	return readArtworkResponse(response)
}

func readArtworkResponse(response *http.Response) ([]byte, string, error) {
	if response.StatusCode >= 300 && response.StatusCode < 400 && response.Header.Get("Location") != "" {
		return nil, response.Header.Get("Location"), nil
	}
	if response.StatusCode != 200 {
		return nil, "", errors.New("artwork response unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return nil, "", errors.New("artwork response exceeds limit")
	}
	return data, "", nil
}

type assetTransport struct{ api, images http.RoundTripper }

func (t assetTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if SafeCacheArtworkURL(request.URL.String()) != "" {
		return t.images.RoundTrip(request)
	}
	return t.api.RoundTrip(request)
}

func newManagedTransport() http.RoundTripper {
	api := NewAPIHTTPClient().Transport
	images := &http.Transport{DialContext: dialPublicArtwork, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 5 * time.Second, ForceAttemptHTTP2: true, MaxIdleConns: 4, IdleConnTimeout: 90 * time.Second}
	return assetTransport{api: api, images: images}
}

func dialPublicArtwork(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("artwork destination unavailable")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("artwork destination unavailable")
	}
	for _, ip := range ips {
		if !publicArtworkIP(ip) {
			return nil, errors.New("artwork destination unavailable")
		}
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	for _, ip := range ips {
		connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return connection, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.New("artwork destination unavailable")
}

func publicArtworkIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, blocked := range []string{"0.0.0.0/8", "100.64.0.0/10", "198.18.0.0/15", "192.0.0.0/24", "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "fec0::/10"} {
		if netip.MustParsePrefix(blocked).Contains(ip) {
			return false
		}
	}
	return true
}
