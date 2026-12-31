package server

import (
	"context"
	"kitandbard/internal/hardware"
	"net/http"
	"time"
)

type HardwareRevisionRequest struct {
	Revision string `json:"revision"`
}
type HardwareTokenRequest struct {
	Token string `json:"token"`
}

func (a *accountHandlers) copyAlarmsPreview(w http.ResponseWriter, r *http.Request) {
	var input hardware.HardwareCopyRequest
	if !readJSON(w, r, &input) || !a.hardwareAccess(w, r) || !a.hardwareTarget(w, input.TargetID) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := a.opts.Hardware.CopyPreview(ctx, r.PathValue("id"), input)
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) || !a.hardwareTarget(w, input.TargetID) {
		return
	}
	replyJSON(w, 200, result)
}

func (a *accountHandlers) copyAlarmsApply(w http.ResponseWriter, r *http.Request) {
	var input hardware.HardwareCopyApply
	if !readJSON(w, r, &input) || !a.hardwareAccess(w, r) || !a.hardwareTarget(w, input.TargetID) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := a.opts.Hardware.CopyApply(ctx, r.PathValue("id"), input)
	a.recordSetting(ctx, input.TargetID, "alarms_copy", err)
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) || !a.hardwareTarget(w, input.TargetID) {
		return
	}
	replyJSON(w, 200, result)
}

func (a *accountHandlers) hardwareTarget(w http.ResponseWriter, id string) bool {
	if !visiblePlayer(a.opts.Players.Current(), id) {
		apiError(w, 404, "player_not_available")
		return false
	}
	return true
}

func (a *accountHandlers) undoHardwarePreview(w http.ResponseWriter, r *http.Request) {
	var input HardwareRevisionRequest
	if !readJSON(w, r, &input) || !a.hardwareAccess(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := a.opts.Hardware.UndoPreview(ctx, r.PathValue("id"), input.Revision)
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) {
		return
	}
	replyJSON(w, 200, result)
}

func (a *accountHandlers) undoHardwareApply(w http.ResponseWriter, r *http.Request) {
	var input HardwareTokenRequest
	if !readJSON(w, r, &input) || !a.hardwareAccess(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := a.opts.Hardware.UndoApply(ctx, r.PathValue("id"), input.Token)
	a.recordSetting(ctx, r.PathValue("id"), "settings_undo", err)
	if err != nil {
		hardwareError(w, err)
		return
	}
	if !a.hardwareAccess(w, r) {
		return
	}
	replyJSON(w, 200, result)
}
