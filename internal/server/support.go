package server

import (
	"cmp"
	"context"
	"net/http"
	"runtime"
	"slices"

	"kitandbard/internal/health"
	"kitandbard/internal/modules"
	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

// SupportOptions carries non-sensitive runtime metadata for the sanitized support summary.
type SupportOptions struct {
	Version        string
	License        string
	SourceURL      string
	SchemaVersions func(context.Context) (string, []SupportSchemaVersion, error)
	SevenZip       bool
	FFmpeg         bool
	StudioMedia    bool
}

// SupportModuleVersion identifies one enabled module and its version.
type SupportModuleVersion struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}

// SupportSchemaVersion records one active SQLite store's PRAGMA user_version.
type SupportSchemaVersion struct {
	Store   string `json:"store"`
	Version int    `json:"version"`
}

// SupportDependency summarizes one dependency check by kind and status only,
// omitting hostnames, resolver IPs, and public addresses.
type SupportDependency struct {
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// SupportHelpers reports optional server helper availability without file paths.
type SupportHelpers struct {
	SevenZip      bool `json:"seven_zip"`
	FFmpeg        bool `json:"ffmpeg"`
	StudioMedia   bool `json:"studio_media"`
	ReviewEncoder bool `json:"review_encoder"`
}

// SupportPlayerCapability summarizes non-identifying player model, firmware,
// connection state, and observed hardware capabilities.
type SupportPlayerCapability struct {
	Model       string `json:"model"`
	Firmware    string `json:"firmware"`
	Connection  string `json:"connection"`
	MQTTSession string `json:"mqtt_session"`
	NightLight  bool   `json:"night_light"`
	DayNight    bool   `json:"day_night"`
	Headphones  bool   `json:"headphones"`
}

// SupportSummary is a sanitized, copyable diagnostic bundle safe to paste in bug
// reports. It never includes player names/IDs, card titles, listening history,
// public or LAN IP addresses, hostnames, callback URLs, tokens, or API keys.
type SupportSummary struct {
	Version       string                    `json:"version"`
	Edition       string                    `json:"edition"`
	License       string                    `json:"license"`
	SourceURL     string                    `json:"source_url"`
	Modules       []SupportModuleVersion    `json:"modules"`
	Platform      string                    `json:"platform"`
	GoVersion     string                    `json:"go_version"`
	AuthMode      string                    `json:"auth_mode"`
	HTTPS         bool                      `json:"https"`
	Ready         bool                      `json:"ready"`
	Storage       string                    `json:"storage"`
	StorageLayout string                    `json:"storage_layout"`
	Schemas       []SupportSchemaVersion    `json:"schemas"`
	Account       string                    `json:"account"`
	StudioAccount string                    `json:"studio_account"`
	HealthState   string                    `json:"health_state"`
	Dependencies  []SupportDependency       `json:"dependencies"`
	Helpers       SupportHelpers            `json:"helpers"`
	Players       []SupportPlayerCapability `json:"players"`
	RequestID     string                    `json:"request_id"`
}

func (a *accountHandlers) systemSupport(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	replyJSON(w, http.StatusOK, a.buildSupportSummary(ctx, reqid.From(r.Context())))
}

func (a *accountHandlers) buildSupportSummary(ctx context.Context, requestID string) SupportSummary {
	status := a.inspect(ctx)
	layout, schemas := a.supportSchemas(ctx)
	verdict := health.StateOK
	if a.opts.Health != nil {
		if current := a.opts.Health.Current().State; current != "" {
			verdict = current
		}
	}
	version := a.opts.Support.Version
	if version == "" {
		version = "dev"
	}
	license := a.opts.Support.License
	if license == "" {
		license = "AGPL-3.0-only"
	}
	return SupportSummary{
		Version:       version,
		Edition:       "community",
		License:       license,
		SourceURL:     a.opts.Support.SourceURL,
		Modules:       supportModules(a.opts.Modules),
		Platform:      runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion:     runtime.Version(),
		AuthMode:      status.Authentication,
		HTTPS:         a.secure,
		Ready:         status.Ready,
		Storage:       status.Storage,
		StorageLayout: layout,
		Schemas:       schemas,
		Account:       status.Account,
		StudioAccount: status.StudioAccount,
		HealthState:   verdict,
		Dependencies:  a.supportDependencies(),
		Helpers: SupportHelpers{
			SevenZip:      a.opts.Support.SevenZip,
			FFmpeg:        a.opts.Support.FFmpeg,
			StudioMedia:   a.opts.Support.StudioMedia,
			ReviewEncoder: a.opts.ReviewEncoder != nil,
		},
		Players:   a.supportPlayers(),
		RequestID: requestID,
	}
}

func supportModules(sel modules.Selection) []SupportModuleVersion {
	versions := sel.Versions()
	out := make([]SupportModuleVersion, 0, len(versions))
	for _, name := range sel.Names() {
		out = append(out, SupportModuleVersion{Module: name, Version: versions[name]})
	}
	return out
}

func (a *accountHandlers) supportSchemas(ctx context.Context) (string, []SupportSchemaVersion) {
	if a.opts.Support.SchemaVersions == nil {
		return "unknown", []SupportSchemaVersion{}
	}
	layout, schemas, err := a.opts.Support.SchemaVersions(ctx)
	if err != nil {
		return layout, []SupportSchemaVersion{}
	}
	if schemas == nil {
		schemas = []SupportSchemaVersion{}
	}
	return layout, schemas
}

func (a *accountHandlers) supportDependencies() []SupportDependency {
	if a.opts.Diagnostics == nil {
		return []SupportDependency{}
	}
	results := a.opts.Diagnostics.Current().Results
	out := make([]SupportDependency, 0, len(results))
	for _, res := range results {
		out = append(out, SupportDependency{Kind: res.Kind, Status: res.Status})
	}
	return out
}

func (a *accountHandlers) supportPlayers() []SupportPlayerCapability {
	if a.opts.Players == nil {
		return []SupportPlayerCapability{}
	}
	list := a.opts.Players.Current()
	out := make([]SupportPlayerCapability, 0, len(list.Players))
	for _, p := range list.Players {
		out = append(out, SupportPlayerCapability{
			Model:       p.Model,
			Firmware:    p.Firmware,
			Connection:  p.Connection,
			MQTTSession: p.MQTTSession,
			NightLight:  p.Model != "" && yoto.HasNightLight(p.Model),
			DayNight:    p.DayNight != nil || p.DayMode != nil,
			Headphones:  p.HeadphoneConnection != "",
		})
	}
	slices.SortFunc(out, func(x, y SupportPlayerCapability) int {
		if c := cmp.Compare(x.Model, y.Model); c != 0 {
			return c
		}
		if c := cmp.Compare(x.Firmware, y.Firmware); c != 0 {
			return c
		}
		if c := cmp.Compare(x.Connection, y.Connection); c != 0 {
			return c
		}
		return cmp.Compare(x.MQTTSession, y.MQTTSession)
	})
	return out
}
