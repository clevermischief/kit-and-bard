package server

import (
	"context"
	"net/http"
)

// DisconnectRequest names which enabled module grant to disconnect locally ("players" or "studio").
type DisconnectRequest struct {
	App string `json:"app"`
}

// DisconnectResult reports local disconnect completion. UpstreamRevoked stays false
// because this operation only forgets the local grant.
type DisconnectResult struct {
	OK              bool   `json:"ok"`
	App             string `json:"app"`
	UpstreamRevoked bool   `json:"upstream_revoked"`
}

func (a *accountHandlers) disconnect(w http.ResponseWriter, r *http.Request) {
	var input DisconnectRequest
	if !readJSON(w, r, &input) {
		return
	}
	app := normalizeApp(input.App)
	if _, _, ok := a.grant(app); !ok {
		apiError(w, http.StatusBadRequest, "unknown_app")
		return
	}
	if err := a.disconnectGrant(r.Context(), app); err != nil {
		a.logger.WarnContext(r.Context(), "account disconnect failed", "app", app, "err", err)
		apiError(w, http.StatusServiceUnavailable, "disconnect_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, DisconnectResult{OK: true, App: app, UpstreamRevoked: false})
}

// disconnectGrant invalidates pending OAuth attempts, fences in-flight callbacks,
// and forgets the module's local refresh credential while preserving household data.
func (a *accountHandlers) disconnectGrant(ctx context.Context, app string) error {
	app = normalizeApp(app)
	v, _, ok := a.grant(app)
	if !ok {
		return nil
	}
	unlock := a.lockGrant(app)
	defer unlock()
	a.mu.Lock()
	a.disconnectGen[app]++
	for key, attempt := range a.attempts {
		if normalizeApp(attempt.app) == app {
			delete(a.attempts, key)
		}
	}
	a.mu.Unlock()
	return v.Disconnect(ctx)
}

// The final generation check and vault commit are one operation. Network code
// exchange remains outside this lock so a disconnect can invalidate it.
func (a *accountHandlers) lockGrant(app string) func() {
	lock := &a.playersGrant
	if normalizeApp(app) == "studio" {
		lock = &a.studioGrant
	}
	lock.Lock()
	return lock.Unlock
}
