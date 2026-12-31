package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceConfigRoundTrip(t *testing.T) {
	var put []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/device-v2/dev-a/config" || r.Header.Get("Authorization") != "Bearer at" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"device":{"deviceId":"dev-a","mac":"x","config":` +
				`{"alarms":["1111100,0710,4OD25,,,8,1"],"maxVolumeLimit":"16","futureField":{"a":1}}}}`))
		case http.MethodPut:
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("content type %q", r.Header.Get("Content-Type"))
			}
			put, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}
	}))
	defer srv.Close()
	api := API{HTTP: srv.Client(), Base: srv.URL}

	cfg, err := api.DeviceConfig(context.Background(), "at", "dev-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg) != 3 || string(cfg["futureField"]) != `{"a":1}` {
		t.Fatalf("config = %v", cfg)
	}
	if err := api.PutDeviceConfig(context.Background(), "at", "dev-a", cfg); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		DeviceID string         `json:"deviceId"`
		Config   map[string]any `json:"config"`
	}
	if err := json.Unmarshal(put, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.DeviceID != "dev-a" || len(sent.Config) != 3 || sent.Config["mac"] != nil {
		t.Errorf("PUT body = %s", put)
	}
}

func TestDeviceConfigErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"device":{}}`))
	}))
	defer srv.Close()
	api := API{HTTP: srv.Client(), Base: srv.URL}

	if _, err := api.DeviceConfig(context.Background(), "at", "dev-a"); err == nil {
		t.Error("want error for an answer without a config block")
	}
	err := api.PutDeviceConfig(context.Background(), "at", "dev-a", DeviceConfig{"alarms": json.RawMessage(`[]`)})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusForbidden || err.Error() != "yoto PUT /device-v2/dev-a/config: HTTP 403" {
		t.Errorf("err = %v", err)
	}
}
