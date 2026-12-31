// Package server holds HTTP routes, middleware and the player SSE broker.
package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"kitandbard/internal/auth"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

// Bound resource use for each HTTP connection.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 1 << 16
)

// Options configures New.
type Options struct {
	Addr     string
	Logger   *slog.Logger
	Web      fs.FS // the built PWA (web.App)
	Boot     Boot
	Security SecurityOptions
	Accounts *AccountOptions
}

// New returns the HTTP server. Callers own its lifecycle (ListenAndServe, Shutdown).
func New(opts Options) (*http.Server, error) {
	if opts.Accounts != nil {
		if !opts.Accounts.Modules.Valid() {
			return nil, errors.New("invalid module selection")
		}
		opts.Boot.Modules = opts.Accounts.Modules.Names()
	}
	app, err := newSPA(opts.Web, opts.Boot)
	if err != nil {
		return nil, err
	}
	guard, err := newGuard(opts.Security)
	if err != nil {
		return nil, err
	}
	handler, err := configuredRoutes(app, opts.Accounts, guard, opts.Logger)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              opts.Addr,
		Handler:           requestCorrelation(opts.Logger, nil, securityHeaders(guard.protect(handler))),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(opts.Logger.Handler(), slog.LevelWarn),
	}, nil
}

// validAccountOptions requires each enabled module's grant vault, and an HTTP client
// for each configured app.
func validAccountOptions(opts *AccountOptions) bool {
	grant := func(enabled bool, v *vault.Vault, oauth yoto.OAuth) bool {
		return !enabled || (v != nil && (oauth.ClientID == "" || oauth.HTTP != nil))
	}
	return opts.Now != nil && opts.Random != nil && (opts.AuthMode != auth.ModeAdmin || opts.Local != nil) &&
		grant(opts.Modules.Players(), opts.Vault, opts.OAuth) && grant(opts.Modules.Studio(), opts.StudioVault, opts.StudioOAuth)
}

func configuredRoutes(app *spa, opts *AccountOptions, guard *requestGuard, logger *slog.Logger) (http.Handler, error) {
	mux := http.NewServeMux()
	var accounts *accountHandlers
	mux.HandleFunc("GET /healthz", handleHealthz)
	if opts != nil {
		canonical := *opts
		mode, err := auth.NormalizeMode(canonical.AuthMode)
		if err != nil {
			return nil, err
		}
		canonical.AuthMode = mode
		opts = &canonical
		if !validAccountOptions(opts) {
			return nil, errors.New("invalid account dependencies or AUTH_MODE")
		}
		u, _ := url.Parse(guard.origin)
		a := &accountHandlers{opts: *opts, logger: logger, secure: u.Scheme == "https", webReady: len(app.index) > 0,
			sameOrigin: guard.sameOrigin, attempts: make(map[string]authorization), disconnectGen: make(map[string]uint64),
			dataTokens: make(map[string]dataActionToken), keyLimits: newKeyLimiter(), jukeboxPage: app.jukebox}
		a.mount(mux)
		accounts = a
	}
	mux.HandleFunc("GET /readyz", readyHandler(accounts))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		apiError(w, http.StatusNotFound, "unknown_endpoint")
	})
	mux.HandleFunc("/yoto/", func(w http.ResponseWriter, _ *http.Request) { apiError(w, http.StatusNotFound, "unknown_endpoint") })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		app.ServeHTTP(w, r)
	})
	if accounts != nil {
		return accounts.apiBoundary(mux), nil
	}
	return mux, nil
}

// handleHealthz is the liveness probe.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"ok":true}`))
}
