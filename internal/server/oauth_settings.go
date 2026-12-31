package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

// OAuthSettingsStore persists operator Yoto OAuth application overrides.
type OAuthSettingsStore interface {
	LoadOAuthOverrides(context.Context) (yoto.OAuthOverrides, error)
	SaveOAuthOverrides(context.Context, yoto.OAuthOverrides) error
}

// OAuthSettingsOptions wires runtime Yoto OAuth configuration editing in Settings.
type OAuthSettingsOptions struct {
	Env   yoto.OAuthEnvConfig
	Store OAuthSettingsStore
}

// OAuthSettingsView is the public JSON view of effective and override Yoto OAuth settings.
type OAuthSettingsView struct {
	PlayersMode              string   `json:"players_mode"`
	PlayersClientID          string   `json:"players_client_id"`
	EffectivePlayersClientID string   `json:"effective_players_client_id"`
	EffectivePlayersCallback string   `json:"effective_players_callback"`
	PlayersSource            string   `json:"players_source"`
	EnvPlayersConfigured     bool     `json:"env_players_configured"`
	StudioMode               string   `json:"studio_mode"`
	StudioClientID           string   `json:"studio_client_id"`
	EffectiveStudioClientID  string   `json:"effective_studio_client_id"`
	EffectiveStudioCallback  string   `json:"effective_studio_callback"`
	StudioSource             string   `json:"studio_source"`
	EnvStudioConfigured      bool     `json:"env_studio_configured"`
	CustomRedirectURI        string   `json:"custom_redirect_uri"`
	EnvRedirectURI           string   `json:"env_redirect_uri"`
	DefaultRedirectURI       string   `json:"default_redirect_uri"`
	RelayURL                 string   `json:"relay_url"`
	DefaultPlayersClientID   string   `json:"default_players_client_id"`
	DefaultStudioClientID    string   `json:"default_studio_client_id"`
	ReauthRequired           []string `json:"reauth_required,omitempty"`
}

// OAuthSettingsUpdate updates operator Yoto OAuth overrides from Settings.
type OAuthSettingsUpdate struct {
	PlayersMode       string `json:"players_mode"`
	PlayersClientID   string `json:"players_client_id"`
	StudioMode        string `json:"studio_mode"`
	StudioClientID    string `json:"studio_client_id"`
	CustomRedirectURI string `json:"custom_redirect_uri"`
}

func (a *accountHandlers) systemOAuth(w http.ResponseWriter, r *http.Request) {
	if a.opts.OAuthConfig.Store == nil {
		apiError(w, http.StatusServiceUnavailable, "oauth_settings_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	saved, err := a.opts.OAuthConfig.Store.LoadOAuthOverrides(ctx)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	resolved, err := yoto.ResolveOAuth(a.opts.OAuthConfig.Env, saved)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "oauth_settings_invalid")
		return
	}
	replyJSON(w, http.StatusOK, buildOAuthSettingsView(a.opts.OAuthConfig.Env, saved, resolved, nil))
}

func (a *accountHandlers) saveSystemOAuth(w http.ResponseWriter, r *http.Request) {
	if a.opts.OAuthConfig.Store == nil {
		apiError(w, http.StatusServiceUnavailable, "oauth_settings_unavailable")
		return
	}
	var input OAuthSettingsUpdate
	if !readJSON(w, r, &input) {
		return
	}
	saved := normalizeOAuthUpdate(input)
	resolved, err := yoto.ResolveOAuth(a.opts.OAuthConfig.Env, saved)
	if err != nil {
		apiError(w, http.StatusBadRequest, "invalid_oauth_settings")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := a.opts.OAuthConfig.Store.SaveOAuthOverrides(ctx, saved); err != nil {
		apiError(w, http.StatusServiceUnavailable, "oauth_settings_not_saved")
		return
	}
	reauth, err := a.applyResolvedOAuth(ctx, resolved)
	if err != nil {
		a.logger.WarnContext(ctx, "oauth settings reconfigure failed", "err", err)
		apiError(w, http.StatusServiceUnavailable, "oauth_settings_not_applied")
		return
	}
	replyJSON(w, http.StatusOK, buildOAuthSettingsView(a.opts.OAuthConfig.Env, saved, resolved, reauth))
}

func normalizeOAuthUpdate(in OAuthSettingsUpdate) yoto.OAuthOverrides {
	mode := func(raw string) string {
		trimmed := strings.ToLower(strings.TrimSpace(raw))
		if trimmed == "" {
			return yoto.OAuthModeInherit
		}
		return trimmed
	}
	out := yoto.OAuthOverrides{
		PlayersMode:     mode(in.PlayersMode),
		PlayersClientID: strings.TrimSpace(in.PlayersClientID),
		StudioMode:      mode(in.StudioMode),
		StudioClientID:  strings.TrimSpace(in.StudioClientID),
		RedirectURI:     strings.TrimSpace(in.CustomRedirectURI),
	}
	if out.PlayersMode != yoto.OAuthModeCustom {
		out.PlayersClientID = ""
	}
	if out.StudioMode != yoto.OAuthModeCustom {
		out.StudioClientID = ""
	}
	return out
}

func (a *accountHandlers) applyResolvedOAuth(ctx context.Context, resolved yoto.ResolvedOAuth) ([]string, error) {
	var reauth []string
	for _, target := range []struct {
		app     string
		vault   *vault.Vault
		updated yoto.ResolvedAppOAuth
	}{
		{"players", a.opts.Vault, resolved.Players},
		{"studio", a.opts.StudioVault, resolved.Studio},
	} {
		if target.vault == nil {
			continue
		}
		needSignIn, err := a.reconfigureGrant(ctx, target.app, target.vault, target.updated)
		if err != nil {
			return reauth, err
		}
		if needSignIn {
			reauth = append(reauth, target.app)
		}
	}
	return reauth, nil
}

func (a *accountHandlers) reconfigureGrant(ctx context.Context, app string, v *vault.Vault, next yoto.ResolvedAppOAuth) (bool, error) {
	unlock := a.lockGrant(app)
	defer unlock()
	a.mu.Lock()
	var current yoto.OAuth
	if app == "studio" {
		current = a.opts.StudioOAuth
	} else {
		current = a.opts.OAuth
	}
	updated := current
	updated.ClientID = next.ClientID
	updated.RedirectURI = next.RedirectURI
	changed := current.ClientID != updated.ClientID || current.RedirectURI != updated.RedirectURI
	if changed {
		a.disconnectGen[app]++
		for key, attempt := range a.attempts {
			if normalizeApp(attempt.app) == app {
				delete(a.attempts, key)
			}
		}
	}
	if app == "studio" {
		a.opts.StudioOAuth = updated
	} else {
		a.opts.OAuth = updated
	}
	a.mu.Unlock()
	return v.Reconfigure(ctx, updated, updated.ClientID, updated.RedirectURI)
}

func buildOAuthSettingsView(env yoto.OAuthEnvConfig, saved yoto.OAuthOverrides, resolved yoto.ResolvedOAuth, reauth []string) OAuthSettingsView {
	playersMode := saved.PlayersMode
	if playersMode == "" {
		playersMode = yoto.OAuthModeInherit
	}
	studioMode := saved.StudioMode
	if studioMode == "" {
		studioMode = yoto.OAuthModeInherit
	}
	envPlayers := strings.TrimSpace(env.PlayersClientID) != ""
	envStudio := strings.TrimSpace(env.StudioClientID) != "" || envPlayers
	return OAuthSettingsView{
		PlayersMode:              playersMode,
		PlayersClientID:          saved.PlayersClientID,
		EffectivePlayersClientID: resolved.Players.ClientID,
		EffectivePlayersCallback: resolved.Players.RedirectURI,
		PlayersSource:            resolved.Players.Source,
		EnvPlayersConfigured:     envPlayers,
		StudioMode:               studioMode,
		StudioClientID:           saved.StudioClientID,
		EffectiveStudioClientID:  resolved.Studio.ClientID,
		EffectiveStudioCallback:  resolved.Studio.RedirectURI,
		StudioSource:             resolved.Studio.Source,
		EnvStudioConfigured:      envStudio,
		CustomRedirectURI:        saved.RedirectURI,
		EnvRedirectURI:           strings.TrimSpace(env.RedirectURI),
		DefaultRedirectURI:       resolved.DefaultRedirectURI,
		RelayURL:                 yoto.DefaultCallbackRelayURL,
		DefaultPlayersClientID:   yoto.DefaultPlayersClientID,
		DefaultStudioClientID:    yoto.DefaultStudioClientID,
		ReauthRequired:           reauth,
	}
}
