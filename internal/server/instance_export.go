package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/instanceexport"
)

func (a *accountHandlers) exportCatalog(w http.ResponseWriter, _ *http.Request) {
	if a.opts.Exports == nil {
		apiError(w, http.StatusServiceUnavailable, "export_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Exports.Catalog())
}

func (a *accountHandlers) exportInstance(w http.ResponseWriter, r *http.Request) {
	if a.opts.Exports == nil {
		apiError(w, http.StatusServiceUnavailable, "export_unavailable")
		return
	}
	var selection instanceexport.Selection
	if !readJSON(w, r, &selection) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	raw, err := a.opts.Exports.Export(ctx, selection)
	switch {
	case errors.Is(err, instanceexport.ErrSelection):
		apiError(w, http.StatusBadRequest, "invalid_export_selection")
	case errors.Is(err, instanceexport.ErrTooLarge):
		apiError(w, http.StatusRequestEntityTooLarge, "export_too_large")
	case errors.Is(err, instanceexport.ErrBusy):
		w.Header().Set("Retry-After", "5")
		apiError(w, http.StatusTooManyRequests, "export_busy")
	case err != nil:
		apiError(w, http.StatusServiceUnavailable, "export_unavailable")
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="kit-and-bard-instance-export.json"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	}
}
