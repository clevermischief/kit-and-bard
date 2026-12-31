package yoto

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestArtworkFetchUsesSharedAdmissionAndNoCredentials(t *testing.T) {
	var calls int
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Error("credential sent to public image host")
		}
		if calls == 1 {
			response := answer(302, "")
			response.Header.Set("Location", "https://cdn.yoto.io/final?width=400")
			return response, nil
		}
		return answer(200, "original-gif-bytes"), nil
	}))
	client, err := c.Client("one")
	if err != nil {
		t.Fatal(err)
	}
	data, err := FetchArtwork(t.Context(), client, "https://card-content.yotoplay.com/art?width=400")
	if err != nil || string(data) != "original-gif-bytes" || calls != 2 {
		t.Fatal("public image read failed", err)
	}
}

func TestArtworkFetchRejectsRedirectsPrivateIPsAndBodiesWithoutLeaks(t *testing.T) {
	for _, destination := range []string{"http://10.0.0.1/private", "https://evil.test/file", "https://cdn.yoto.io/art?token=private"} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
			response := answer(302, "private-body")
			response.Header.Set("Location", destination)
			return response, nil
		}))
		client, err := c.Client("one")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := FetchArtwork(t.Context(), client, "https://cdn.yoto.io/art"); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe redirect or credential exposed")
		}
	}
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.1.1", "100.64.1.1", "198.18.0.1", "::1", "fd00::1", "::ffff:127.0.0.1"} {
		if publicArtworkIP(netip.MustParseAddr(address)) {
			t.Fatal("private destination accepted")
		}
	}
	if !publicArtworkIP(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public destination rejected")
	}
}
