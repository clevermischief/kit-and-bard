package main

import (
	"log/slog"
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	t.Parallel()
	info := &debug.BuildInfo{
		Main: debug.Module{Version: "(devel)"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abcdef1234567890"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	if got := resolveVersion("0.1.0", info, true); got != "0.1.0" {
		t.Fatalf("release override = %q, want 0.1.0", got)
	}
	if got := resolveVersion("  0.1.0-rc.1  ", nil, false); got != "0.1.0-rc.1" {
		t.Fatalf("trimmed release override = %q, want 0.1.0-rc.1", got)
	}
	if got := resolveVersion("", info, true); got != "abcdef123456+dirty" {
		t.Fatalf("vcs dirty fallback = %q, want abcdef123456+dirty", got)
	}
	if got := resolveVersion("", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, true); got != "v0.1.0" {
		t.Fatalf("module version fallback = %q, want v0.1.0", got)
	}
	if got := resolveVersion("", nil, false); got != "dev" {
		t.Fatalf("empty fallback = %q, want dev", got)
	}
}

func TestResolveSourceURL(t *testing.T) {
	t.Parallel()
	if got := resolveSourceURL(""); got != defaultSourceURL {
		t.Fatalf("empty source URL = %q, want %q", got, defaultSourceURL)
	}
	if got := resolveSourceURL("https://example.org/fork/kit-and-bard"); got != "https://example.org/fork/kit-and-bard" {
		t.Fatalf("custom source URL = %q", got)
	}
	for _, bad := range []string{"javascript:alert(1)", "https://user:pass@example.org/repo", "not-a-url"} {
		if got := resolveSourceURL(bad); got != defaultSourceURL {
			t.Fatalf("bad source URL %q returned %q, want default", bad, got)
		}
	}
}

func TestReleaseSmokeVersion(t *testing.T) {
	if err := dispatch(slog.Default(), func(string) string { t.Fatal("version read configuration"); return "" }, []string{"--version"}); err != nil {
		t.Fatalf("release smoke --version failed: %v", err)
	}
	if appLicense != "AGPL-3.0-only" {
		t.Fatalf("first-party license: %s", appLicense)
	}
}
