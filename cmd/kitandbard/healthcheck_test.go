package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheckAcceptsReadinessOnlyAndHonorsCancellation(t *testing.T) {
	for _, status := range []int{200, 302, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/readyz" || r.Method != "GET" {
				t.Error("unexpected health request")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(status)
		}))
		err := checkHealth(t.Context(), server.URL+"/readyz")
		server.Close()
		if (err == nil) != (status == 200) {
			t.Fatal("unexpected readiness outcome")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if checkHealth(ctx, "http://127.0.0.1:1/readyz") == nil {
		t.Fatal("ignored canceled health check")
	}
}
