package server

import "log/slog"

//go:generate go run ../../cmd/api-types

// SetupStatus contains public registration guidance, never credentials.
type SetupStatus struct {
	Modules          []string `json:"modules"`
	Mode             string   `json:"auth_mode"`
	NeedsClaim       bool     `json:"needs_claim"`
	Configured       bool     `json:"yoto_configured"`
	Studio           bool     `json:"studio_configured"`
	Callback         string   `json:"callback_url"`
	StudioCallback   string   `json:"studio_callback_url"`
	HTTPS            bool     `json:"https"`
	Paste            bool     `json:"paste_callback"`
	StudioPaste      bool     `json:"studio_paste_callback"`
	UsingRelay       bool     `json:"using_relay"`
	StudioUsingRelay bool     `json:"studio_using_relay"`
}

// AccountStatus is the only account information returned to the browser: the Players
// and Studio grants' states, "not_required" for a disabled module.
type AccountStatus struct {
	Status string `json:"status"`
	Studio string `json:"studio"`
}

// ConnectRequest names the app to sign in with: "players" (or empty) or "studio".
type ConnectRequest struct {
	App string `json:"app"`
}

// OKResponse acknowledges a mutation without echoing its input.
type OKResponse struct {
	OK bool `json:"ok"`
}

// AuthorizationURL is an OAuth authorization link without account tokens.
type AuthorizationURL struct {
	URL string `json:"url"`
}

// CallbackRequest carries a sensitive, one-time authorization code.
type CallbackRequest struct {
	Callback string `json:"callback"`
}

// LogValue redacts full callback URLs and authorization codes.
func (CallbackRequest) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// SessionView exposes a revocation handle, not the browser's bearer credential.
type SessionView struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	Current   bool   `json:"current"`
}

// SessionList always serializes sessions as an array, including when empty.
type SessionList struct {
	Sessions []SessionView `json:"sessions"`
}

// Readiness is intentionally the only detail disclosed by the probe endpoint.
type Readiness struct {
	Ready bool `json:"ready"`
}

// SystemStatus contains local diagnostics, never account identifiers or secrets.
type SystemStatus struct {
	Ready          bool   `json:"ready"`
	Storage        string `json:"storage"`
	Web            string `json:"web"`
	Authentication string `json:"authentication"`
	Account        string `json:"account"`
	StudioAccount  string `json:"studio_account"`
	NeedsAdmin     bool   `json:"needs_admin"`
}
