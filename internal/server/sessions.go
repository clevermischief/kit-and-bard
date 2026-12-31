package server

import (
	"net/http"
)

func (a *accountHandlers) listSessions(w http.ResponseWriter, r *http.Request) {
	if !a.adminEnabled() {
		apiError(w, http.StatusNotFound, "admin_login_disabled")
		return
	}
	u, err := a.identity(r)
	if err != nil {
		apiError(w, http.StatusUnauthorized, "sign_in_required")
		return
	}
	sessions, err := a.opts.Local.Sessions(r.Context(), u.ID)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	result := SessionList{Sessions: make([]SessionView, 0, len(sessions))}
	cookie, _ := r.Cookie(a.cookieName())
	for _, session := range sessions {
		result.Sessions = append(result.Sessions, SessionView{session.IDSha256, session.CreatedAt, session.ExpiresAt,
			session.IDSha256 == bindingKey(cookie.Value)})
	}
	replyJSON(w, http.StatusOK, result)
}

func (a *accountHandlers) revokeSession(w http.ResponseWriter, r *http.Request) {
	if !a.adminEnabled() {
		apiError(w, http.StatusNotFound, "admin_login_disabled")
		return
	}
	u, err := a.identity(r)
	if err != nil {
		apiError(w, http.StatusUnauthorized, "sign_in_required")
		return
	}
	if err := a.opts.Local.RevokeSession(r.Context(), u.ID, r.PathValue("id")); err != nil {
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, OKResponse{OK: true})
}
