package yoto

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"
)

// NewAPIHTTPClient returns the client for api.yotoplay.com and login.yotoplay.com.
func NewAPIHTTPClient() *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// API calls the Yoto REST API with an access token the caller keeps fresh.
type API struct {
	HTTP      *http.Client
	Base      string // APIBase in production
	controls  *Controls
	accountID string
}

// Device is one player from GET /device-v2/devices/mine. Online lags after wake-up.
type Device struct {
	DeviceID     string `json:"deviceId"`
	Name         string `json:"name"`
	Online       bool   `json:"online"`
	DeviceType   string `json:"deviceType"`
	DeviceFamily string `json:"deviceFamily"`
}

// Devices lists the account's players.
func (a API) Devices(ctx context.Context, accessToken string) ([]Device, error) {
	var r struct {
		Devices []Device `json:"devices"`
	}
	if err := a.getJSON(ctx, accessToken, "/device-v2/devices/mine", &r); err != nil {
		return nil, err
	}
	return r.Devices, nil
}

// GetRaw returns the raw JSON body of a GET, for discovery experiments that diff responses.
func (a API) GetRaw(ctx context.Context, accessToken, path string) (json.RawMessage, error) {
	var r json.RawMessage
	if err := a.getJSON(ctx, accessToken, path, &r); err != nil {
		return nil, err
	}
	return r, nil
}

// DeviceConfig is the config block of GET /device-v2/{id}/config, kept field by field as raw
// JSON. PUT replaces the whole block and resets omitted fields, so a write sends back every
// field it read, including ones Kit & Bard does not model.
type DeviceConfig map[string]json.RawMessage

// LogValue protects unknown upstream configuration fields from accidental logs.
func (DeviceConfig) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// DeviceConfig reads a player's settings block.
func (a API) DeviceConfig(ctx context.Context, accessToken, deviceID string) (DeviceConfig, error) {
	var r struct {
		Device struct {
			Config DeviceConfig `json:"config"`
		} `json:"device"`
	}
	if err := a.getJSON(ctx, accessToken, configPath(deviceID), &r); err != nil {
		return nil, err
	}
	if len(r.Device.Config) == 0 {
		return nil, fmt.Errorf("yoto GET %s: no config block in the answer", configPath(deviceID))
	}
	return r.Device.Config, nil
}

// PutDeviceConfig writes a player's whole settings block. Callers hold the player's config
// lock, read the block just before, keep a snapshot and change only their fields.
func (a API) PutDeviceConfig(ctx context.Context, accessToken, deviceID string, cfg DeviceConfig) error {
	body, err := json.Marshal(struct {
		DeviceID string       `json:"deviceId"`
		Config   DeviceConfig `json:"config"`
	}{deviceID, cfg})
	if err != nil {
		return fmt.Errorf("yoto PUT config: encode: %w", err)
	}
	return a.doJSON(ctx, accessToken, apiRequest{method: http.MethodPut, path: configPath(deviceID), body: body}, nil)
}

func configPath(deviceID string) string {
	return "/device-v2/" + url.PathEscape(deviceID) + "/config"
}

// UploadSlot is a one-off presigned URL for one audio file from step 1 of the transcode
// pipeline. URL carries its own credentials in the query string: it never goes into logs,
// errors or client responses.
type UploadSlot struct {
	ID  string
	URL string
}

// LogValue keeps the presigned URL out of logs.
func (s UploadSlot) LogValue() slog.Value { return slog.GroupValue(slog.String("id", s.ID)) }

// AudioUploadSlot asks Yoto for an upload URL. Nothing is uploaded until the caller PUTs a
// file to it.
func (a API) AudioUploadSlot(ctx context.Context, accessToken string) (UploadSlot, error) {
	var r struct {
		Upload struct {
			UploadURL string `json:"uploadUrl"`
			UploadID  string `json:"uploadId"`
		} `json:"upload"`
	}
	const path = "/media/transcode/audio/uploadUrl"
	if err := a.getJSON(ctx, accessToken, path, &r); err != nil {
		return UploadSlot{}, err
	}
	if r.Upload.UploadURL == "" || r.Upload.UploadID == "" {
		return UploadSlot{}, fmt.Errorf("yoto GET %s: no upload URL in the answer", path)
	}
	return UploadSlot{ID: r.Upload.UploadID, URL: r.Upload.UploadURL}, nil
}

// maxAPIBody bounds one REST response; the family library is the largest at a few hundred KB.
const maxAPIBody = 8 << 20

// APIError is a non-2xx answer from the REST API, without the response body.
type APIError struct {
	Method     string // empty means GET
	Path       string
	Status     int
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	m := e.Method
	if m == "" {
		m = http.MethodGet
	}
	return fmt.Sprintf("yoto %s %s: HTTP %d", m, pathLabel(e.Path), e.Status)
}

func (a API) getJSON(ctx context.Context, accessToken, path string, out any) error {
	return a.doJSON(ctx, accessToken, apiRequest{method: http.MethodGet, path: path}, out)
}

// apiRequest is one REST call; body is JSON unless contentType names another type, or nil
// for none.
type apiRequest struct {
	method, path string
	body         []byte
	contentType  string
}

// doJSON decodes a private copy of an admitted, bounded upstream response.
func (a API) doJSON(ctx context.Context, accessToken string, ar apiRequest, out any) error {
	var raw []byte
	var err error
	if a.controls == nil {
		raw, _, _, err = a.once(ctx, accessToken, ar)
	} else if safeRead(ar.method, ar.path) && shareable(ar.path) {
		raw, err = a.sharedRead(ctx, accessToken, ar)
	} else {
		bounded, cancel := a.controls.withBudget(ctx)
		defer cancel()
		raw, err = a.readWithRetry(bounded, accessToken, ar)
	}
	if err != nil {
		return err
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("yoto %s %s: invalid JSON response", ar.method, pathLabel(ar.path))
	}
	return nil
}
