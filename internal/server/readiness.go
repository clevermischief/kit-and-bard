package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/vault"
)

const readinessTimeout = 2 * time.Second

func (a *accountHandlers) inspect(ctx context.Context) SystemStatus {
	state := SystemStatus{Storage: "unavailable", Web: "unavailable", Authentication: a.opts.AuthMode, Account: "unavailable"}
	if a.webReady {
		state.Web = "ok"
	}
	if a.opts.CheckStorage != nil && a.opts.CheckStorage(ctx) == nil {
		state.Storage = "ok"
	}
	state.Account, state.StudioAccount = inspectGrant(ctx, a.opts.Vault), inspectGrant(ctx, a.opts.StudioVault)
	if a.adminEnabled() {
		needsClaim, err := a.opts.Local.NeedsClaim(ctx)
		if err != nil {
			state.Authentication = "unavailable"
		} else {
			state.NeedsAdmin = needsClaim
		}
	}
	state.Ready = ctx.Err() == nil && state.Web == "ok" && state.Storage == "ok" && state.Authentication != "unavailable" &&
		state.Account != "unavailable" && state.StudioAccount != "unavailable"
	return state
}

// inspectGrant is a disabled module's "not_required", or the grant's local state.
func inspectGrant(ctx context.Context, v *vault.Vault) string {
	if v == nil {
		return "not_required"
	}
	if status, err := v.Inspect(ctx); err == nil {
		return status
	}
	return "unavailable"
}

func readyHandler(a *accountHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a == nil {
			replyJSON(w, http.StatusServiceUnavailable, Readiness{Ready: false})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		state := a.inspect(ctx)
		status := http.StatusOK
		if !state.Ready {
			status = http.StatusServiceUnavailable
		}
		replyJSON(w, status, Readiness{Ready: state.Ready})
	}
}

func (a *accountHandlers) systemStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	// A successful report can describe an unready instance. Only /readyz uses
	// HTTP 503 so the authenticated UI can explain which local check failed.
	replyJSON(w, http.StatusOK, a.inspect(ctx))
}
