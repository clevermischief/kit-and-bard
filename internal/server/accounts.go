package server

import (
	"context"
	"io"
	"kitandbard/internal/commandlog"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"kitandbard/internal/auth"
	"kitandbard/internal/battery"
	"kitandbard/internal/diagnostics"
	"kitandbard/internal/hardware"
	"kitandbard/internal/history"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

// AccountOptions wires local authentication and the single household's OAuth.
type AccountOptions struct {
	Modules        modules.Selection
	Studio         StudioSource
	Builder        BuilderService    // the MYO builder, nil until the Studio grant is set up
	Media          StudioMedia       // Studio's kept working files; nil without the Studio module
	Services       ConnectedServices // home services a parent connected; nil without the Studio module
	Reports        ServiceReports    // listening reports to connected services; nil leaves them unavailable
	Hardware       *hardware.Service
	Diagnostics    *diagnostics.Service
	Health         HealthSource // the server track of connection notices
	AuthMode       string
	Local          *auth.Service
	Vault          *vault.Vault // the Players grant
	OAuth          yoto.OAuth
	StudioVault    *vault.Vault // the Studio grant
	StudioOAuth    yoto.OAuth
	Now            func() time.Time
	Random         io.Reader
	CheckStorage   func(context.Context) error
	Players        *PlayerEvents
	PlayerSettings *players.Service
	// SettingsAllowed admits a player to its own settings routes: one on the Players page, or
	// one the household hid from it. Nil admits only players on the Players page.
	SettingsAllowed  func(string) bool
	Commands         PlayerCommander
	SessionControls  SessionControls // commands to what a connected service plays on a player; nil leaves them unavailable
	ParentCommand    ParentCommandHook
	Routines         RoutineSource
	Listeners        ListenerSource
	Heard            HeardSource     // who listened to history entries
	Keys             KeySource       // API keys, jukeboxes among them; nil leaves their routes unavailable
	CommandLog       *commandlog.Log // every command sent or refused, with its source
	Photos           CardPhotoStore
	Library          LibrarySource
	Inspector        CardInspector
	Artwork          ArtworkSource
	Streams          StreamSource
	StreamLimits     StreamLimitSource
	StreamPlays      StreamPlaySource
	Notifications    NotificationSource
	Zone             ZoneSource
	Backup           BackupSource
	History          HistorySource
	HistorySettings  *history.Service
	ReviewEncoder    ReviewEncoder
	Listening        ListeningSource // Stats and In review; nil leaves their routes unavailable
	Shortcuts        ShortcutSource
	Bookmarks        BookmarkSource
	Relationships    RelationshipSource
	Exports          *instanceexport.Service
	BatteryCollector *battery.Service
	Battery          BatterySource
	Support          SupportOptions
	DataPrivacy      DataPrivacyOptions
	Checkin          CheckinSource
	OAuthConfig      OAuthSettingsOptions
}

type accountHandlers struct {
	opts                      AccountOptions
	logger                    *slog.Logger
	secure                    bool
	webReady                  bool
	sameOrigin                func(*http.Request, string) bool
	mu                        sync.Mutex
	attempts                  map[string]authorization
	disconnectGen             map[string]uint64
	playersGrant, studioGrant sync.Mutex
	dataTokens                map[string]dataActionToken
	// keyLimits throttles wrong keys and each key's commands.
	keyLimits *keyLimiter
	// jukeboxPage is the built jukebox page (jukebox.html), empty before a frontend build.
	jukeboxPage []byte
}

type authorization struct {
	pkce    yoto.PKCE
	app     string
	expires time.Time
}

type identityKey struct{}

func (a *accountHandlers) adminEnabled() bool {
	return a.opts.AuthMode == auth.ModeAdmin
}

// apiBoundary makes principal resolution and admin authorization the default
// for every /api/v1/ route in both AUTH_MODE=none and AUTH_MODE=admin.
func (a *accountHandlers) apiBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/api/v1/setup/status", "/api/v1/auth/me", "/api/v1/auth/claim", "/api/v1/auth/login", "/api/v1/auth/logout":
			next.ServeHTTP(w, r)
		default:
			a.require(true, next).ServeHTTP(w, r)
		}
	})
}

func (a *accountHandlers) cookieName() string {
	if a.secure {
		return "__Host-kb-session"
	}
	return "kb-session"
}

func (a *accountHandlers) sessionCookie(w http.ResponseWriter, value string, remove bool) {
	maxAge := 30 * 24 * 60 * 60
	if remove {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: value, Path: "/", //nolint:gosec // Secure tracks HTTPS PUBLIC_URL; HttpOnly and SameSite=Lax are always set
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func (a *accountHandlers) identity(r *http.Request) (auth.Principal, error) {
	if user, ok := r.Context().Value(identityKey{}).(auth.Principal); ok {
		return user, nil
	}
	if !a.adminEnabled() {
		return auth.LocalOwner(), nil
	}
	cookie, err := r.Cookie(a.cookieName())
	if err != nil {
		return auth.Principal{}, err
	}
	return a.opts.Local.Identify(r.Context(), cookie.Value)
}

func (a *accountHandlers) attachPrincipal(w http.ResponseWriter, r *http.Request, user auth.Principal) *http.Request {
	if r.Context().Value(identityKey{}) != nil {
		return r
	}
	if a.adminEnabled() {
		// Renew the browser cookie with the same sliding lifetime as SQLite.
		if cookie, err := r.Cookie(a.cookieName()); err == nil {
			a.sessionCookie(w, cookie.Value, false)
		}
	}
	return r.WithContext(context.WithValue(r.Context(), identityKey{}, user))
}

func (a *accountHandlers) require(admin bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		source := commandlog.CommandSource{Kind: commandlog.KindWeb, Via: viaFor(r.Pattern)}
		user, err := a.identity(r)
		if err != nil {
			apiError(w, http.StatusUnauthorized, "sign_in_required")
			return
		}
		if admin && user.Role != "admin" {
			apiError(w, http.StatusForbidden, "admin_required")
			return
		}
		r = a.attachPrincipal(w, r, user)
		if a.adminEnabled() {
			source.ID, source.Name = user.ID, user.Name
		}
		next.ServeHTTP(w, r.WithContext(commandlog.WithSource(r.Context(), source)))
	})
}

func (a *accountHandlers) setupStatus(w http.ResponseWriter, r *http.Request) {
	claim := false
	var err error
	if a.adminEnabled() {
		claim, err = a.opts.Local.NeedsClaim(r.Context())
	}
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	a.mu.Lock()
	playersOAuth, studioOAuth := a.opts.OAuth, a.opts.StudioOAuth
	a.mu.Unlock()
	playersRelay := playersOAuth.RedirectURI == yoto.DefaultCallbackRelayURL
	studioRelay := studioOAuth.RedirectURI == yoto.DefaultCallbackRelayURL
	playersCB, _ := url.Parse(playersOAuth.RedirectURI)
	studioCB, _ := url.Parse(studioOAuth.RedirectURI)
	replyJSON(w, http.StatusOK, SetupStatus{
		Mode:             a.opts.AuthMode,
		NeedsClaim:       claim,
		Configured:       a.opts.Modules.Players() && playersOAuth.ClientID != "",
		Studio:           a.opts.Modules.Studio() && studioOAuth.ClientID != "",
		Callback:         playersOAuth.RedirectURI,
		StudioCallback:   studioOAuth.RedirectURI,
		HTTPS:            a.secure,
		Paste:            !a.secure && playersCB != nil && playersCB.Scheme == "https" && !playersRelay,
		StudioPaste:      !a.secure && studioCB != nil && studioCB.Scheme == "https" && !studioRelay,
		UsingRelay:       playersRelay,
		StudioUsingRelay: studioRelay,
		Modules:          a.opts.Modules.Names(),
	})
}

func (a *accountHandlers) accountStatus(w http.ResponseWriter, r *http.Request) {
	state := AccountStatus{Status: "not_required", Studio: "not_required"}
	for _, item := range []struct {
		vault  *vault.Vault
		target *string
	}{{a.opts.Vault, &state.Status}, {a.opts.StudioVault, &state.Studio}} {
		if item.vault == nil {
			continue
		}
		status, err := item.vault.Status(r.Context())
		if err != nil {
			apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
			return
		}
		*item.target = status
	}
	replyJSON(w, http.StatusOK, state)
}

// grant is one enabled app's vault and OAuth client; ok is false for an unknown or
// disabled app.
func (a *accountHandlers) grant(app string) (v *vault.Vault, oauth yoto.OAuth, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch app {
	case "", "players":
		return a.opts.Vault, a.opts.OAuth, a.opts.Vault != nil
	case "studio":
		return a.opts.StudioVault, a.opts.StudioOAuth, a.opts.StudioVault != nil
	default:
		return nil, yoto.OAuth{}, false
	}
}
