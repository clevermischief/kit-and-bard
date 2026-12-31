package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"kitandbard/internal/yoto"
)

func (a *accountHandlers) oauthCookie() string {
	if a.secure {
		return "__Host-kb-oauth"
	}
	return "kb-oauth"
}

func (a *accountHandlers) connect(w http.ResponseWriter, r *http.Request) {
	var input ConnectRequest
	if !readJSON(w, r, &input) {
		return
	}
	_, oauth, ok := a.grant(input.App)
	if !ok {
		apiError(w, http.StatusBadRequest, "unknown_app")
		return
	}
	if oauth.ClientID == "" {
		apiError(w, http.StatusConflict, "yoto_not_configured")
		return
	}
	p, err := yoto.NewPKCE(a.opts.Random)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "sign_in_unavailable")
		return
	}
	buf := make([]byte, 32)
	if _, err := io.ReadFull(a.opts.Random, buf); err != nil {
		apiError(w, http.StatusServiceUnavailable, "sign_in_unavailable")
		return
	}
	binding := hex.EncodeToString(buf)
	if !a.remember(r, binding, input.App, p) {
		apiError(w, http.StatusTooManyRequests, "sign_in_unavailable")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: a.oauthCookie(), Value: binding, Path: "/", //nolint:gosec // Secure tracks HTTPS PUBLIC_URL; HttpOnly and SameSite=Lax are always set
		Secure: a.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	replyJSON(w, http.StatusOK, AuthorizationURL{URL: oauth.AuthorizeURL(p)})
}

func bindingKey(binding string) string {
	sum := sha256.Sum256([]byte(binding))
	return hex.EncodeToString(sum[:])
}

func (a *accountHandlers) remember(r *http.Request, binding, app string, p yoto.PKCE) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.opts.Now()
	for key, attempt := range a.attempts {
		if !now.Before(attempt.expires) {
			delete(a.attempts, key)
		}
	}
	if old, err := r.Cookie(a.oauthCookie()); err == nil {
		delete(a.attempts, bindingKey(old.Value))
	}
	if len(a.attempts) >= 64 {
		return false
	}
	a.attempts[bindingKey(binding)] = authorization{p, app, now.Add(10 * time.Minute)}
	return true
}

func normalizeApp(app string) string {
	if app == "" || app == "players" {
		return "players"
	}
	return app
}

func (a *accountHandlers) consume(r *http.Request, state string) (authorization, uint64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cookie, err := r.Cookie(a.oauthCookie())
	if err != nil || len(cookie.Value) != 64 {
		return authorization{}, 0, errors.New("missing sign-in attempt")
	}
	key := bindingKey(cookie.Value)
	attempt, exists := a.attempts[key]
	if !exists || !a.opts.Now().Before(attempt.expires) ||
		subtle.ConstantTimeCompare([]byte(state), []byte(attempt.pkce.State)) != 1 {
		return authorization{}, 0, errors.New("invalid sign-in attempt")
	}
	delete(a.attempts, key) // One exchange attempt even when the upstream fails.
	return attempt, a.disconnectGen[normalizeApp(attempt.app)], nil
}

func (a *accountHandlers) finish(r *http.Request, q url.Values) error {
	if q.Get("error") != "" || len(q["state"]) != 1 || len(q["code"]) != 1 || q.Get("code") == "" {
		return errors.New("authorization failed")
	}
	attempt, gen, err := a.consume(r, q.Get("state"))
	if err != nil {
		return err
	}
	// The app comes from the server-side attempt, never from the callback, so a code
	// is exchanged with the client and stored in the grant it was issued for.
	v, oauth, ok := a.grant(attempt.app)
	if !ok {
		return errors.New("authorization failed")
	}
	now := a.opts.Now()
	pair, err := oauth.Exchange(r.Context(), now, attempt.pkce, q.Get("code"))
	if err != nil {
		return errors.New("authorization failed")
	}
	unlock := a.lockGrant(attempt.app)
	defer unlock()
	// Fence late callbacks against a disconnect that happened while Exchange was in flight.
	a.mu.Lock()
	stale := a.disconnectGen[normalizeApp(attempt.app)] != gen
	a.mu.Unlock()
	if stale {
		return errors.New("authorization failed")
	}
	return v.Put(r.Context(), now, pair)
}

func (a *accountHandlers) callback(w http.ResponseWriter, r *http.Request) {
	if err := a.finish(r, r.URL.Query()); err != nil {
		http.Redirect(w, r, "/?account=failed", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: a.oauthCookie(), Path: "/", MaxAge: -1, //nolint:gosec // Secure tracks HTTPS PUBLIC_URL; HttpOnly and SameSite=Lax are always set
		Secure: a.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/?account=connected", http.StatusSeeOther)
}

func (a *accountHandlers) complete(w http.ResponseWriter, r *http.Request) {
	var input CallbackRequest
	if !readJSON(w, r, &input) {
		return
	}
	u, err := url.Parse(input.Callback)
	if err != nil || u == nil || u.User != nil || u.Fragment != "" || !a.matchesRegisteredCallback(r, u) {
		apiError(w, http.StatusBadRequest, "invalid_callback")
		return
	}
	if err := a.finish(r, u.Query()); err != nil {
		apiError(w, http.StatusBadRequest, "authorization_failed")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: a.oauthCookie(), Path: "/", MaxAge: -1, //nolint:gosec // Secure tracks HTTPS PUBLIC_URL; HttpOnly and SameSite=Lax are always set
		Secure: a.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	replyJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (a *accountHandlers) matchesRegisteredCallback(r *http.Request, u *url.URL) bool {
	for _, raw := range a.callbackCandidates(r) {
		registered, err := url.Parse(raw)
		if err == nil && registered != nil && u.Scheme == registered.Scheme && u.Host == registered.Host && u.Path == registered.Path {
			return true
		}
	}
	return false
}

func (a *accountHandlers) callbackCandidates(r *http.Request) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if app, ok := a.pendingAttemptAppLocked(r); ok {
		if app == "studio" {
			return []string{a.opts.StudioOAuth.RedirectURI}
		}
		return []string{a.opts.OAuth.RedirectURI}
	}
	candidates := []string{a.opts.OAuth.RedirectURI}
	if a.opts.StudioVault != nil && a.opts.StudioOAuth.RedirectURI != "" {
		candidates = append(candidates, a.opts.StudioOAuth.RedirectURI)
	}
	return candidates
}

func (a *accountHandlers) pendingAttemptAppLocked(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(a.oauthCookie())
	if err != nil || len(cookie.Value) != 64 {
		return "", false
	}
	attempt, exists := a.attempts[bindingKey(cookie.Value)]
	if !exists {
		return "", false
	}
	return normalizeApp(attempt.app), true
}
