package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/battery"
)

type BatterySource interface {
	BatteryReport(context.Context, battery.Filter) (battery.BatteryReport, error)
}

func (a *accountHandlers) batteryConfig(w http.ResponseWriter, _ *http.Request) {
	if a.opts.BatteryCollector == nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	replyJSON(w, 200, a.opts.BatteryCollector.Config())
}

func (a *accountHandlers) saveBatteryConfig(w http.ResponseWriter, r *http.Request) {
	if a.opts.BatteryCollector == nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	var change battery.BatteryConfigChange
	if !readJSON(w, r, &change) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	config, err := a.opts.BatteryCollector.Configure(ctx, change)
	switch {
	case errors.Is(err, battery.ErrInvalid):
		apiError(w, 400, "invalid_battery_settings")
	case errors.Is(err, battery.ErrConflict):
		apiError(w, 409, "battery_settings_changed")
	case errors.Is(err, battery.ErrConfirmation):
		apiError(w, 409, "battery_retention_confirmation_required")
	case err != nil:
		apiError(w, 503, "battery_unavailable")
	default:
		replyJSON(w, 200, config)
	}
}

func (a *accountHandlers) batteryReport(w http.ResponseWriter, r *http.Request) {
	if a.opts.Battery == nil || a.opts.HistorySettings == nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	now := a.opts.Now()
	f, ok := batteryFilter(r, now, a.opts.HistorySettings.Retention().Days)
	if !ok {
		apiError(w, 400, "invalid_battery_filter")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	report, err := a.opts.Battery.BatteryReport(ctx, f)
	if errors.Is(err, battery.ErrTooLarge) {
		apiError(w, 413, "battery_report_too_large")
		return
	}
	if err != nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	replyJSON(w, 200, report)
}

func batteryFilter(r *http.Request, now time.Time, historyDays int) (battery.Filter, bool) {
	f := battery.Filter{PlayerID: r.PathValue("id"), Now: now.UnixMilli(), From: now.Add(-36 * time.Hour).UnixMilli(), To: now.UnixMilli() + 1,
		HistoryCutoff: now.Add(-time.Duration(historyDays) * 24 * time.Hour).UnixMilli()}
	for key, dest := range map[string]*int64{"from": &f.From, "to": &f.To} {
		if raw := r.URL.Query().Get(key); raw != "" {
			at, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return f, false
			}
			*dest = at
		}
	}
	// A phone's clock a little ahead of the server's asks for a moment that has not happened
	// yet: the report ends now instead of being refused (clock skew guard).
	f.To = min(f.To, f.Now+1)
	return f, len(f.PlayerID) > 0 && len(f.PlayerID) <= 128 && f.From >= 0 && f.To > f.From && f.To-f.From <= 31*24*time.Hour.Milliseconds()
}
