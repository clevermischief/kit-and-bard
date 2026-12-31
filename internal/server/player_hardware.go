package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/hardware"
	"kitandbard/internal/yoto"
)

func (a *accountHandlers) hardwareAccess(w http.ResponseWriter, r *http.Request) bool {
	if a.opts.Hardware == nil || a.opts.Players == nil {
		apiError(w, 503, "hardware_unavailable")
		return false
	}
	state, err := a.opts.Vault.Inspect(r.Context())
	if err != nil || (state != "ok" && state != "refreshing") {
		apiError(w, 409, "hardware_unavailable")
		return false
	}
	if !a.settingsPlayer(r.PathValue("id")) {
		apiError(w, 404, "player_not_available")
		return false
	}
	return true
}

// settingsPlayer reports whether a player's own settings may be read and changed. Copy
// destinations stay limited to players on the Players page (hardwareTarget).
func (a *accountHandlers) settingsPlayer(id string) bool {
	if a.opts.SettingsAllowed != nil {
		return a.opts.SettingsAllowed(id)
	}
	return visiblePlayer(a.opts.Players.Current(), id)
}

func (a *accountHandlers) playerHardware(w http.ResponseWriter, r *http.Request) {
	if !a.hardwareAccess(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	view, err := a.opts.Hardware.Load(ctx, r.PathValue("id"))
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) {
		return
	}
	replyJSON(w, 200, view)
}

func (a *accountHandlers) changePlayerHardware(w http.ResponseWriter, r *http.Request) {
	var input hardware.HardwareChange
	if !readJSON(w, r, &input) || !a.hardwareAccess(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	view, err := a.opts.Hardware.Change(ctx, r.PathValue("id"), input)
	a.recordSetting(ctx, r.PathValue("id"), "settings", err)
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) {
		return
	}
	replyJSON(w, 200, view)
}

func hardwareError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, hardware.ErrInvalid):
		apiError(w, 400, "invalid_hardware_settings")
	case errors.Is(err, hardware.ErrConflict):
		apiError(w, 409, "hardware_changed")
	case errors.Is(err, hardware.ErrUncertain):
		apiError(w, 409, "hardware_save_uncertain")
	case errors.Is(err, yoto.ErrScopeMissing):
		apiError(w, 403, "hardware_scope_missing")
	case errors.Is(err, yoto.ErrSignInRequired):
		apiError(w, 409, "hardware_sign_in_required")
	default:
		apiError(w, 503, "hardware_unavailable")
	}
}
