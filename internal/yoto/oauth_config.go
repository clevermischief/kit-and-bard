package yoto

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// OAuth override modes stored in Settings.
const (
	OAuthModeInherit = "inherit"
	OAuthModeDefault = "default"
	OAuthModeCustom  = "custom"
)

// OAuthEnvConfig holds the initial server-level OAuth configuration from environment variables.
type OAuthEnvConfig struct {
	PublicURL       string
	PlayersClientID string
	StudioClientID  string
	RedirectURI     string
}

// OAuthOverrides holds operator-saved Settings overrides for Players and Studio OAuth apps.
type OAuthOverrides struct {
	PlayersMode     string
	PlayersClientID string
	StudioMode      string
	StudioClientID  string
	RedirectURI     string
}

// ResolvedAppOAuth is the effective OAuth registration for one workspace module.
type ResolvedAppOAuth struct {
	ClientID      string
	RedirectURI   string
	Source        string // "default", "env", or "settings"
	UsingDefault  bool
	UsingRelay    bool
	PasteCallback bool
}

// ResolvedOAuth is the effective OAuth configuration for both Players and Studio.
type ResolvedOAuth struct {
	Players            ResolvedAppOAuth
	Studio             ResolvedAppOAuth
	DefaultRedirectURI string
}

// ValidateClientID checks a trimmed public OAuth client ID.
func ValidateClientID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > 128 {
		return "", errors.New("client ID must be 1 to 128 characters")
	}
	for _, r := range id {
		if r <= 0x20 || r >= 0x7f {
			return "", errors.New("client ID must contain printable ASCII without spaces")
		}
	}
	return id, nil
}

// ValidateCallbackURI validates an OAuth callback URL.
// It accepts the built-in HTTPS relay, HTTPS /yoto/callback or /callback URLs,
// and loopback HTTP /yoto/callback or /callback URLs, with no userinfo, query or fragment.
func ValidateCallbackURI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("callback URL must be HTTPS (or HTTP loopback) with path /yoto/callback or /callback")
	}
	if u.Path != "/yoto/callback" && u.Path != "/callback" {
		return "", errors.New("callback URL must use path /yoto/callback or /callback")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopbackHost(u.Hostname())) {
		return "", errors.New("callback URL must use HTTPS (or HTTP loopback)")
	}
	return u.String(), nil
}

// InstanceCallbackURI returns the self-hosted instance's own /yoto/callback URL for custom apps.
func InstanceCallbackURI(publicURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(publicURL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("PUBLIC_URL must be an HTTP(S) origin")
	}
	cb := *u
	cb.Path = "/yoto/callback"
	cb.RawQuery = ""
	cb.Fragment = ""
	if cb.Scheme == "http" && !isLoopbackHost(cb.Hostname()) {
		cb.Scheme = "https"
	}
	return ValidateCallbackURI(cb.String())
}

// ResolveOAuth computes effective Players and Studio OAuth settings from environment defaults
// and Settings overrides. Settings overrides take precedence over environment values, which
// take precedence over Kit & Bard's built-in official public clients and HTTPS relay.
func ResolveOAuth(env OAuthEnvConfig, saved OAuthOverrides) (ResolvedOAuth, error) {
	publicHTTPS, instanceCB, err := parsePublicCallback(env.PublicURL)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	envRedirect, err := optionalCallbackURI(env.RedirectURI)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	savedRedirect, err := optionalCallbackURI(saved.RedirectURI)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	envPlayers, envStudio, err := resolveEnvClients(env)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	base := appResolveContext{
		envRedirect:   envRedirect,
		savedRedirect: savedRedirect,
		instanceCB:    instanceCB,
		publicHTTPS:   publicHTTPS,
	}
	players, err := resolveSingleApp(appResolveInput{mode: saved.PlayersMode, savedID: saved.PlayersClientID, envID: envPlayers, defaultID: DefaultPlayersClientID}, base)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	studio, err := resolveSingleApp(appResolveInput{mode: saved.StudioMode, savedID: saved.StudioClientID, envID: envStudio, defaultID: DefaultStudioClientID}, base)
	if err != nil {
		return ResolvedOAuth{}, err
	}
	return ResolvedOAuth{Players: players, Studio: studio, DefaultRedirectURI: instanceCB}, nil
}

type appResolveInput struct {
	mode      string
	savedID   string
	envID     string
	defaultID string
}

type appResolveContext struct {
	envRedirect   string
	savedRedirect string
	instanceCB    string
	publicHTTPS   bool
}

func parsePublicCallback(publicURL string) (bool, string, error) {
	pub, err := url.Parse(strings.TrimSpace(publicURL))
	if err != nil || pub.Host == "" || (pub.Scheme != "https" && pub.Scheme != "http") {
		return false, "", errors.New("PUBLIC_URL must be an HTTP(S) origin")
	}
	instanceCB, err := InstanceCallbackURI(publicURL)
	return pub.Scheme == "https", instanceCB, err
}

func resolveEnvClients(env OAuthEnvConfig) (string, string, error) {
	players, err := optionalClientID(env.PlayersClientID)
	if err != nil {
		return "", "", err
	}
	studio, err := optionalClientID(env.StudioClientID)
	if err != nil {
		return "", "", err
	}
	// A self-hoster's own single env client ID serves both Players and Studio unless Studio has its own.
	if studio == "" && players != "" {
		studio = players
	}
	return players, studio, nil
}

func optionalCallbackURI(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return ValidateCallbackURI(raw)
}

func resolveSingleApp(in appResolveInput, ctx appResolveContext) (ResolvedAppOAuth, error) {
	normMode, err := normalizeOAuthMode(in.mode)
	if err != nil {
		return ResolvedAppOAuth{}, err
	}
	out, err := selectAppClient(normMode, in.savedID, in.envID, in.defaultID)
	if err != nil {
		return ResolvedAppOAuth{}, err
	}
	out.RedirectURI = selectAppRedirect(out.UsingDefault, normMode, ctx)
	out.UsingRelay = out.RedirectURI == DefaultCallbackRelayURL
	cb, _ := url.Parse(out.RedirectURI)
	out.PasteCallback = !ctx.publicHTTPS && cb != nil && cb.Scheme == "https" && !out.UsingRelay
	return out, nil
}

func selectAppClient(mode, savedID, envID, defaultID string) (ResolvedAppOAuth, error) {
	switch mode {
	case OAuthModeDefault:
		return ResolvedAppOAuth{ClientID: defaultID, Source: "default", UsingDefault: true}, nil
	case OAuthModeCustom:
		id, err := ValidateClientID(savedID)
		if err != nil {
			return ResolvedAppOAuth{}, err
		}
		return ResolvedAppOAuth{ClientID: id, Source: "settings"}, nil
	default: // OAuthModeInherit
		if envID != "" {
			return ResolvedAppOAuth{ClientID: envID, Source: "env"}, nil
		}
		return ResolvedAppOAuth{ClientID: defaultID, Source: "default", UsingDefault: true}, nil
	}
}

func selectAppRedirect(usingDefault bool, mode string, ctx appResolveContext) string {
	if usingDefault {
		if ctx.envRedirect != "" && mode == OAuthModeInherit {
			return ctx.envRedirect
		}
		return DefaultCallbackRelayURL
	}
	if ctx.savedRedirect != "" {
		return ctx.savedRedirect
	}
	if ctx.envRedirect != "" {
		return ctx.envRedirect
	}
	return ctx.instanceCB
}

func normalizeOAuthMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", OAuthModeInherit:
		return OAuthModeInherit, nil
	case OAuthModeDefault:
		return OAuthModeDefault, nil
	case OAuthModeCustom:
		return OAuthModeCustom, nil
	default:
		return "", errors.New("invalid OAuth mode")
	}
}

func optionalClientID(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return ValidateClientID(raw)
}

func isLoopbackHost(name string) bool {
	if strings.EqualFold(name, "localhost") {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}
