package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"kitandbard/internal/diagnostics"
	"kitandbard/internal/health"
)

// HealthSource is the server track of the connection notices.
type HealthSource interface {
	Current() health.Verdict
}

// HealthReport is the server's verdict plus what the browser keeps for the
// phone track, which must still work when this server cannot be reached: the
// public resolvers its outside check tries, and the away-from-home wording.
type HealthReport struct {
	Verdict   health.Verdict `json:"verdict"`
	Resolvers []string       `json:"resolvers"`
	Away      string         `json:"away"`
}

// AwayRequest changes only the away-from-home wording.
type AwayRequest struct {
	Away string `json:"away"`
}

// NewHealthReport adds the household's diagnostics settings to a verdict. A
// Studio-only server has no diagnostics and reports the defaults.
func NewHealthReport(verdict health.Verdict, diag *diagnostics.Service) HealthReport {
	cfg := diagnostics.DefaultConfig()
	if diag != nil {
		cfg = diag.Current().Config
	}
	return HealthReport{Verdict: verdict, Resolvers: cfg.Resolvers, Away: cfg.Away}
}

func (a *accountHandlers) systemHealth(w http.ResponseWriter, _ *http.Request) {
	verdict := health.Verdict{State: health.StateOK}
	if a.opts.Health != nil {
		verdict = a.opts.Health.Current()
	}
	replyJSON(w, http.StatusOK, NewHealthReport(verdict, a.opts.Diagnostics))
}

func (a *accountHandlers) diagnosticsAway(w http.ResponseWriter, r *http.Request) {
	if a.opts.Diagnostics == nil {
		apiError(w, http.StatusServiceUnavailable, "diagnostics_unavailable")
		return
	}
	var input AwayRequest
	if !readJSON(w, r, &input) {
		return
	}
	if input.Away != diagnostics.AwayHome && input.Away != diagnostics.AwayVPN {
		apiError(w, http.StatusBadRequest, "invalid_away")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.opts.Diagnostics.SetAway(ctx, input.Away); err != nil {
		apiError(w, http.StatusConflict, "diagnostics_config_not_saved")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Diagnostics.Current())
}

// PublishHealth sends a verdict to every open tab. It is state, not
// history: it is never replayed on resume and has no event ID, so a tab's resume
// point stays on its last snapshot. A full queue skips it; tabs also read
// /api/v1/system/health when they connect and every minute.
func (b *PlayerEvents) PublishHealth(report HealthReport) {
	data, err := json.Marshal(report)
	if err != nil {
		return
	}
	frame := playerEvent{kind: "health", data: string(data)}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	for client := range b.clients {
		select {
		case client.queue <- frame:
		default:
			b.dropped++
		}
	}
}
