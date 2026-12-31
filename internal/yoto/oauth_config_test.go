package yoto

import "testing"

func TestResolveOAuthDefaults(t *testing.T) {
	// Fresh install with no env vars uses built-in Kit & Bard defaults and the HTTPS relay,
	// without requiring paste-back even over plain LAN HTTP.
	got, err := ResolveOAuth(OAuthEnvConfig{PublicURL: "http://192.168.1.50:8080"}, OAuthOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Players.ClientID != DefaultPlayersClientID || !got.Players.UsingDefault || !got.Players.UsingRelay || got.Players.PasteCallback {
		t.Fatalf("unexpected default Players resolution: %+v", got.Players)
	}
	if got.Studio.ClientID != DefaultStudioClientID || !got.Studio.UsingDefault || !got.Studio.UsingRelay || got.Studio.PasteCallback {
		t.Fatalf("unexpected default Studio resolution: %+v", got.Studio)
	}
	if got.DefaultRedirectURI != "https://192.168.1.50:8080/yoto/callback" {
		t.Fatalf("DefaultRedirectURI = %q", got.DefaultRedirectURI)
	}
}

func TestResolveOAuthEnvOverrides(t *testing.T) {
	// Env override sets initial custom apps and switches callback to the instance callback with paste-back on LAN HTTP.
	env := OAuthEnvConfig{PublicURL: "http://192.168.1.50:8080", PlayersClientID: "env-players", StudioClientID: "env-studio"}
	got, err := ResolveOAuth(env, OAuthOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Players.ClientID != "env-players" || got.Players.Source != "env" || got.Players.UsingRelay || !got.Players.PasteCallback {
		t.Fatalf("unexpected env Players resolution: %+v", got.Players)
	}
	if got.Studio.ClientID != "env-studio" || got.Studio.Source != "env" || got.Studio.RedirectURI != "https://192.168.1.50:8080/yoto/callback" {
		t.Fatalf("unexpected env Studio resolution: %+v", got.Studio)
	}
}

func TestResolveOAuthSettingsOverrides(t *testing.T) {
	// Settings can force Kit & Bard default even when env configured a custom client ID,
	// and can set a custom Studio client ID independently.
	env := OAuthEnvConfig{PublicURL: "http://192.168.1.50:8080", PlayersClientID: "env-players", StudioClientID: "env-studio"}
	got, err := ResolveOAuth(env, OAuthOverrides{
		PlayersMode:    OAuthModeDefault,
		StudioMode:     OAuthModeCustom,
		StudioClientID: "settings-studio",
		RedirectURI:    "https://custom.example/yoto/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Players.ClientID != DefaultPlayersClientID || got.Players.RedirectURI != DefaultCallbackRelayURL || !got.Players.UsingRelay {
		t.Fatalf("Settings default Players override failed: %+v", got.Players)
	}
	if got.Studio.ClientID != "settings-studio" || got.Studio.Source != "settings" || got.Studio.RedirectURI != "https://custom.example/yoto/callback" {
		t.Fatalf("Settings custom Studio override failed: %+v", got.Studio)
	}
}

func TestResolveOAuthRejectsInvalidInputs(t *testing.T) {
	base := OAuthEnvConfig{PublicURL: "https://home.example"}
	for _, tc := range []struct {
		name  string
		saved OAuthOverrides
	}{
		{"bad mode", OAuthOverrides{PlayersMode: "magic"}},
		{"empty custom players id", OAuthOverrides{PlayersMode: OAuthModeCustom}},
		{"whitespace client id", OAuthOverrides{StudioMode: OAuthModeCustom, StudioClientID: "bad id"}},
		{"non-loopback http callback", OAuthOverrides{PlayersMode: OAuthModeCustom, PlayersClientID: "cid", RedirectURI: "http://lan.home/yoto/callback"}},
		{"callback wrong path", OAuthOverrides{PlayersMode: OAuthModeCustom, PlayersClientID: "cid", RedirectURI: "https://home.example/other"}},
		{"callback with query", OAuthOverrides{PlayersMode: OAuthModeCustom, PlayersClientID: "cid", RedirectURI: "https://home.example/yoto/callback?x=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ResolveOAuth(base, tc.saved); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
