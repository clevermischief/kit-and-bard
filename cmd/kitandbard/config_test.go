package main

import (
	"context"
	"log/slog"
	"net"
	"testing"

	"kitandbard/internal/checkin"
	"kitandbard/internal/yoto"
)

func TestCheckinURLConfiguration(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		bad       bool
	}{
		{"", checkin.DefaultEndpoint, false},
		{"off", "", false},
		{"NONE", "", false},
		{"disabled", "", false},
		{"https://checkin.example/v1/checkin/", "https://checkin.example/v1/checkin", false},
		{"ftp://checkin.example/v1/checkin", "", true},
		{"https://user:pass@checkin.example/v1/checkin", "", true},
	} {
		got, err := resolveCheckinURL(tc.raw)
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("resolveCheckinURL(%q) = (%q, %v), want (%q, bad=%v)", tc.raw, got, err, tc.want, tc.bad)
		}
	}
}

func TestHistoryRetentionConfiguration(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
		bad  bool
	}{
		{"", 365, false}, {"30", 30, false}, {"3650", 3650, false},
		{"0", 0, true}, {"-1", 0, true}, {"3651", 0, true}, {"forever", 0, true},
	} {
		days, err := historyRetentionDays(tc.raw)
		if (err != nil) != tc.bad || days != tc.want {
			t.Fatal(tc.raw, days, err)
		}
	}
}

func TestOAuthDefaultClientsAndRelay(t *testing.T) {
	// Without custom client IDs, Kit & Bard defaults to the official public apps and HTTPS relay.
	defaultCfg, err := readConfig(t.Context(), func(key string) string {
		switch key {
		case "PUBLIC_URL":
			return "http://192.168.1.50:8080"
		case "PUBLIC_HOSTS":
			return "localhost"
		}
		return ""
	}, t.TempDir())
	if err != nil {
		t.Fatalf("default config failed: %v", err)
	}
	if defaultCfg.oauth.ClientID != yoto.DefaultPlayersClientID || defaultCfg.oauth.RedirectURI != yoto.DefaultCallbackRelayURL {
		t.Errorf("default Players oauth = %+v", defaultCfg.oauth)
	}
	if defaultCfg.studioOAuth.ClientID != yoto.DefaultStudioClientID || defaultCfg.studioOAuth.RedirectURI != yoto.DefaultCallbackRelayURL {
		t.Errorf("default Studio oauth = %+v", defaultCfg.studioOAuth)
	}
}

func TestCallbackDefaultsAndValidation(t *testing.T) {

	for _, tc := range []struct {
		public, override, want string
		bad                    bool
	}{
		{"http://127.0.0.1:8080", "", "http://127.0.0.1:8080/yoto/callback", false},
		{"http://kitandbard.lan:8080", "", "https://kitandbard.lan:8080/yoto/callback", false},
		{"https://dashboard.test", "", "https://dashboard.test/yoto/callback", false},
		{"http://kitandbard.lan:8080", "http://kitandbard.lan:8080/yoto/callback", "", true},
		{"http://localhost:8080", "https://user:password@example.test/yoto/callback", "", true},
	} {
		cfg, err := readConfig(t.Context(), func(key string) string {
			switch key {
			case "PUBLIC_URL":
				return tc.public
			case "YOTO_PLAYERS_CLIENT_ID":
				return "custom-client"
			case "YOTO_REDIRECT_URI":
				return tc.override
			case "PUBLIC_HOSTS":
				return "localhost"
			}
			return ""
		}, t.TempDir())
		if (err != nil) != tc.bad {
			t.Fatalf("callback validation: %v", err)
		}
		if !tc.bad && cfg.oauth.RedirectURI != tc.want {
			t.Errorf("callback %s want %s", cfg.oauth.RedirectURI, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readConfig(ctx, func(string) string { return "" }, t.TempDir()); err == nil {
		t.Fatal("canceled config accepted")
	}
}

func TestOutboundEnvironmentBudgetValidation(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		bad        bool
	}{
		{"YOTO_ACCOUNT_RPS", "3.5", false}, {"YOTO_ACCOUNT_BURST", "6", false},
		{"YOTO_INSTANCE_RPS", "NaN", true}, {"YOTO_ACCOUNT_RPS", "-1", true},
		{"YOTO_INSTANCE_BURST", "0", true}, {"YOTO_ACCOUNT_BURST", "bad", true},
	} {
		p, err := outboundPolicy(func(key string) string {
			if key == tc.key {
				return tc.value
			}
			return ""
		})
		if err == nil {
			c, initErr := newOutbound(t.Context(), p, slog.New(slog.DiscardHandler))
			err = initErr
			if c != nil {
				if err := c.Close(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
		}
		if (err != nil) != tc.bad {
			t.Errorf("%s validation failed: %v", tc.key, err)
		}
	}
}

func TestDashboardModeConfiguration(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{{"", "none"}, {"none", "none"}, {"admin", "admin"}, {"local", "admin"}} {
		cfg, err := readConfig(t.Context(), func(key string) string {
			switch key {
			case "AUTH_MODE":
				return tc.raw
			case "PUBLIC_HOSTS":
				return "localhost"
			}
			return ""
		}, t.TempDir())
		if err != nil || cfg.mode != tc.want {
			t.Errorf("%q did not configure %q: %v", tc.raw, tc.want, err)
		}
	}
}

func TestProductionEnvRefusesNoLoginMode(t *testing.T) {
	// Fail-closed startup guard: AUTH_MODE=none must be refused in production.
	for _, envKey := range []string{"KB_ENV", "APP_ENV", "ENVIRONMENT"} {
		env := map[string]string{envKey: "production", "PUBLIC_HOSTS": "localhost"}
		if _, err := readConfig(t.Context(), func(key string) string { return env[key] }, t.TempDir()); err == nil {
			t.Errorf("%s=production accepted AUTH_MODE=none", envKey)
		}
	}
	adminEnv := map[string]string{"KB_ENV": "production", "AUTH_MODE": "admin", "PUBLIC_HOSTS": "localhost"}
	if cfg, err := readConfig(t.Context(), func(key string) string { return adminEnv[key] }, t.TempDir()); err != nil || cfg.mode != "admin" {
		t.Errorf("KB_ENV=production rejected AUTH_MODE=admin: %v", err)
	}
}

func TestProductionEnvAndPublicIPRefuseNoLoginMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"public LISTEN_ADDR", map[string]string{"LISTEN_ADDR": "203.0.113.10:8080", "PUBLIC_HOSTS": "localhost"}},
		{"public IPv6 LISTEN_ADDR", map[string]string{"LISTEN_ADDR": "[2001:db8::1]:8080", "PUBLIC_HOSTS": "localhost"}},
		{"public PUBLIC_URL", map[string]string{"PUBLIC_URL": "https://203.0.113.10", "PUBLIC_HOSTS": "localhost"}},
		{"public PUBLIC_HOSTS", map[string]string{"PUBLIC_HOSTS": "localhost,198.51.100.7"}},
		{"public PUBLIC_ALIASES", map[string]string{"PUBLIC_HOSTS": "localhost", "PUBLIC_ALIASES": "https://198.51.100.7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := readConfig(t.Context(), func(key string) string { return tc.env[key] }, t.TempDir()); err == nil {
				t.Fatalf("AUTH_MODE=none accepted %s", tc.name)
			}
			adminEnv := map[string]string{"AUTH_MODE": "admin"}
			for k, v := range tc.env {
				adminEnv[k] = v
			}
			if _, err := readConfig(t.Context(), func(key string) string { return adminEnv[key] }, t.TempDir()); err != nil {
				t.Fatalf("AUTH_MODE=admin rejected %s: %v", tc.name, err)
			}
		})
	}
	lanEnv := map[string]string{"LISTEN_ADDR": "192.168.1.20:8080", "PUBLIC_URL": "http://192.168.1.20:8080", "PUBLIC_HOSTS": "10.0.0.5,127.0.0.1,kitandbard.local,nas"}
	if _, err := readConfig(t.Context(), func(key string) string { return lanEnv[key] }, t.TempDir()); err != nil {
		t.Fatalf("AUTH_MODE=none rejected private LAN IPs/hostnames: %v", err)
	}
}

func TestProductionEnvPublicHostnameRefusesNoLoginMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"public hostname PUBLIC_URL", map[string]string{"PUBLIC_URL": "https://yoto.example.com", "PUBLIC_HOSTS": "localhost"}},
		{"public hostname PUBLIC_HOSTS", map[string]string{"PUBLIC_HOSTS": "localhost,yoto.example.com"}},
		{"public hostname PUBLIC_ALIASES", map[string]string{"PUBLIC_HOSTS": "localhost", "PUBLIC_ALIASES": "https://yoto.example.com"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertPublicHostnameNoLoginGuard(t, tc.name, tc.env)
		})
	}
}

func assertPublicHostnameNoLoginGuard(t *testing.T, name string, base map[string]string) {
	t.Helper()
	if _, err := readConfig(t.Context(), func(key string) string { return base[key] }, t.TempDir()); err == nil {
		t.Fatalf("AUTH_MODE=none accepted %s without ALLOW_LAN_NO_AUTH", name)
	}
	withKey := func(extraKey, extraVal string) func(string) string {
		return func(key string) string {
			if key == extraKey {
				return extraVal
			}
			return base[key]
		}
	}
	if _, err := readConfig(t.Context(), withKey("ALLOW_LAN_NO_AUTH", "1"), t.TempDir()); err != nil {
		t.Fatalf("ALLOW_LAN_NO_AUTH=1 rejected %s: %v", name, err)
	}
	if _, err := readConfig(t.Context(), withKey("AUTH_MODE", "admin"), t.TempDir()); err != nil {
		t.Fatalf("AUTH_MODE=admin rejected %s: %v", name, err)
	}
}

func TestLocalInterfaceIPFilterRejectsPublicAddresses(t *testing.T) {
	for _, tc := range []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"10.0.0.5", true},
		{"192.168.1.20", true},
		{"172.16.0.4", true},
		{"fe80::1", true},
		{"203.0.113.10", false},
		{"198.51.100.7", false},
		{"2001:db8::1", false},
	} {
		got := isLocalInterfaceIP(parseIPForTest(t, tc.ip))
		if got != tc.want {
			t.Errorf("isLocalInterfaceIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

// Each app asks only for its own scopes; one own registration may serve both.
func TestStudioAppConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, players, studio, want string }{
		{"YOTO_PLAYERS_CLIENT_ID", "players-app", "studio-app", "studio-app"},
		{"YOTO_PLAYERS_CLIENT_ID", "own-app", "", "own-app"},
		{"YOTO_CLIENT_ID", "older-name", "", "older-name"},
	} {
		env := map[string]string{"PUBLIC_HOSTS": "localhost", tc.name: tc.players, "YOTO_STUDIO_CLIENT_ID": tc.studio}
		cfg, err := readConfig(t.Context(), func(name string) string { return env[name] }, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if cfg.oauth.ClientID != tc.players || cfg.oauth.Scope != yoto.ScopesPlayers {
			t.Error("Players app", cfg.oauth.ClientID, cfg.oauth.Scope)
		}
		if cfg.studioOAuth.ClientID != tc.want || cfg.studioOAuth.Scope != yoto.ScopesStudio || cfg.studioOAuth.RedirectURI != cfg.oauth.RedirectURI {
			t.Error("Studio app", cfg.studioOAuth.ClientID, cfg.studioOAuth.Scope)
		}
	}
}

func TestPlayersClientIDRefusesTwoDifferentNames(t *testing.T) {
	env := map[string]string{"YOTO_PLAYERS_CLIENT_ID": "new", "YOTO_CLIENT_ID": "old"}
	if _, err := playersClientID(func(name string) string { return env[name] }); err == nil {
		t.Fatal("two different Players client IDs accepted")
	}
	env["YOTO_CLIENT_ID"] = "new"
	if id, err := playersClientID(func(name string) string { return env[name] }); err != nil || id != "new" {
		t.Fatal(id, err)
	}
}

func parseIPForTest(t *testing.T, raw string) net.IP {
	t.Helper()
	ip := net.ParseIP(raw)
	if ip == nil {
		t.Fatalf("invalid test IP %q", raw)
	}
	return ip
}

func TestStudioMediaSwitch(t *testing.T) {
	for raw, want := range map[string]bool{"": true, "on": true, "ON": true, "off": false, "0": false} {
		if got, err := mediaSwitch(raw); err != nil || got != want {
			t.Errorf("%q: %v %v", raw, got, err)
		}
	}
	if _, err := mediaSwitch("maybe"); err == nil {
		t.Error("maybe accepted")
	}
}
