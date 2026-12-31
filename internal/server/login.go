package server

import (
	"net"
	"net/http"

	"kitandbard/internal/auth"
)

func (a *accountHandlers) login(claim bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.adminEnabled() {
			apiError(w, http.StatusNotFound, "local_login_disabled")
			return
		}
		var attempt auth.Attempt
		if !readJSON(w, r, &attempt) {
			return
		}
		attempt.IP, _, _ = net.SplitHostPort(r.RemoteAddr) // Never trust forwarded IPs.
		token, err := a.opts.Local.Login(r.Context(), attempt, claim)
		if err != nil {
			apiError(w, http.StatusUnauthorized, "authentication_rejected")
			return
		}
		// Revoke the browser's old session after creating its new one.
		if old, err := r.Cookie(a.cookieName()); err == nil {
			if err := a.opts.Local.Logout(r.Context(), old.Value); err != nil {
				_ = a.opts.Local.Logout(r.Context(), token)
				apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
				return
			}
		}
		a.sessionCookie(w, token, false)
		replyJSON(w, http.StatusOK, OKResponse{OK: true})
	}
}

func (a *accountHandlers) me(w http.ResponseWriter, r *http.Request) {
	user, err := a.identity(r)
	if err != nil {
		apiError(w, http.StatusUnauthorized, "sign_in_required")
		return
	}
	if a.adminEnabled() {
		if cookie, err := r.Cookie(a.cookieName()); err == nil {
			a.sessionCookie(w, cookie.Value, false)
		}
	}
	replyJSON(w, http.StatusOK, user)
}

func (a *accountHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if a.adminEnabled() {
		if cookie, err := r.Cookie(a.cookieName()); err == nil {
			if err := a.opts.Local.Logout(r.Context(), cookie.Value); err != nil {
				apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
				return
			}
		}
	}
	a.sessionCookie(w, "", true)
	replyJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (a *accountHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	if !a.adminEnabled() {
		apiError(w, http.StatusNotFound, "local_login_disabled")
		return
	}
	var input auth.PasswordChange
	if !readJSON(w, r, &input) {
		return
	}
	user, err := a.identity(r)
	if err != nil {
		apiError(w, http.StatusUnauthorized, "sign_in_required")
		return
	}
	input.IP, _, _ = net.SplitHostPort(r.RemoteAddr)
	if err := a.opts.Local.ChangePassword(r.Context(), user, input); err != nil {
		apiError(w, http.StatusUnauthorized, "authentication_rejected")
		return
	}
	a.sessionCookie(w, "", true)
	replyJSON(w, http.StatusOK, OKResponse{OK: true})
}
