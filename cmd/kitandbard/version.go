package main

import (
	"net/url"
	"runtime/debug"
	"strings"
)

const (
	defaultSourceURL = "https://github.com/clevermischief/kit-and-bard"
	appLicense       = "AGPL-3.0-only"
)

//nolint:gochecknoglobals // build-time metadata injected via -ldflags -X; never mutated at runtime
var (
	releaseVersion string
	sourceURL      string
)

// buildVersion returns the release version stamped via -ldflags, or the Go build info / VCS revision, or "dev".
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	return resolveVersion(releaseVersion, info, ok)
}

func resolveVersion(override string, info *debug.BuildInfo, ok bool) string {
	if trimmed := strings.TrimSpace(override); trimmed != "" {
		return trimmed
	}
	if !ok || info == nil {
		return "dev"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	var rev string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			rev = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if rev != "" {
		if modified {
			return rev + "+dirty"
		}
		return rev
	}
	return "dev"
}

// buildSourceURL returns the corresponding-source repository URL (AGPL-3.0-only).
func buildSourceURL() string {
	return resolveSourceURL(sourceURL)
}

func resolveSourceURL(override string) string {
	trimmed := strings.TrimSpace(override)
	if trimmed == "" {
		return defaultSourceURL
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return defaultSourceURL
	}
	return u.String()
}
