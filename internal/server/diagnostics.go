package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/diagnostics"
)

func (a *accountHandlers) diagnosticsReport(w http.ResponseWriter, r *http.Request) {
	if a.opts.Diagnostics == nil {
		apiError(w, http.StatusServiceUnavailable, "diagnostics_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Diagnostics.Current())
}

func (a *accountHandlers) diagnosticsCheck(w http.ResponseWriter, r *http.Request) {
	if a.opts.Diagnostics == nil {
		apiError(w, http.StatusServiceUnavailable, "diagnostics_unavailable")
		return
	}
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	if !a.opts.Diagnostics.Request(a.opts.Now()) {
		w.Header().Set("Retry-After", "60")
		apiError(w, http.StatusTooManyRequests, "diagnostics_cooldown")
		return
	}
	replyJSON(w, http.StatusAccepted, a.opts.Diagnostics.Current())
}

func (a *accountHandlers) diagnosticsConfig(w http.ResponseWriter, r *http.Request) {
	if a.opts.Diagnostics == nil {
		apiError(w, http.StatusServiceUnavailable, "diagnostics_unavailable")
		return
	}
	var cfg diagnostics.Config
	if !readJSON(w, r, &cfg) {
		return
	}
	if err := cfg.Validate(); err != nil {
		apiError(w, http.StatusBadRequest, "invalid_diagnostics_config")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.opts.Diagnostics.Configure(ctx, cfg); err != nil {
		apiError(w, http.StatusConflict, "diagnostics_config_not_saved")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Diagnostics.Current())
}
