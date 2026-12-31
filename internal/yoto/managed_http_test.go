package yoto

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestManagedTransportKeepsStreamingBodyAliveUntilClose(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		select {
		case <-release:
			_, _ = io.WriteString(w, `{"devices":[]}`)
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	c, _ := controlled(t, fastPolicy(), srv.Client().Transport)
	client, err := c.Client("one")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/device-v2/devices/mine", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	close(release)
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != `{"devices":[]}` {
		t.Fatalf("response context ended before body read: %v", err)
	}
}

func TestManagedRESTActuallyRetriesButOAuthNeverDoes(t *testing.T) {
	var apiCalls, tokenCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			tokenCalls.Add(1)
			w.WriteHeader(503)
			_, _ = io.WriteString(w, `{"error":"temporarily_unavailable"}`)
			return
		}
		if apiCalls.Add(1) == 1 {
			w.WriteHeader(502)
			return
		}
		_, _ = io.WriteString(w, `{"devices":[]}`)
	}))
	defer srv.Close()
	c, clock := controlled(t, fastPolicy(), srv.Client().Transport)
	a, err := c.API("one", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Devices(t.Context(), "private"); err != nil || apiCalls.Load() != 2 {
		t.Fatalf("managed REST retry failed: %v", err)
	}
	o := OAuth{HTTP: a.HTTP, LoginBase: srv.URL, ClientID: "client", RedirectURI: "https://example.test/yoto/callback"}
	if _, err := o.Refresh(t.Context(), clock.Now(), "single-use"); err == nil || tokenCalls.Load() != 1 {
		t.Fatal("refresh request retried")
	}
}
