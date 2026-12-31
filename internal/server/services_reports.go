package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"kitandbard/internal/listenreport"
	"kitandbard/internal/services"
)

// ServiceReports keeps the parent's listening-report settings for each connected service:
// off until turned on, who is who, a default listener or Don't report, and Count
// chapters heard while offline, off until turned on.
type ServiceReports interface {
	For(ctx context.Context, connection int64) (listenreport.Settings, error)
	Save(ctx context.Context, s listenreport.Settings) error
}

// ServiceReportMatch is one household listener profile matched to one of the service's
// listeners.
type ServiceReportMatch struct {
	Profile  int64  `json:"profile"`
	Listener string `json:"listener"`
}

// ServiceReportSettings is a connected service's listening-report settings. DefaultListener
// "" is Don't report.
type ServiceReportSettings struct {
	Enabled         bool                 `json:"enabled"`
	Who             []ServiceReportMatch `json:"who"`
	DefaultListener string               `json:"default_listener"`
	Offline         bool                 `json:"offline"`
}

// ServiceReportsView is the settings with the service's listeners to match, read from its
// titles. ListenersError is a reason code when they could not be read.
type ServiceReportsView struct {
	Settings       ServiceReportSettings `json:"settings"`
	Listeners      []ServiceListener     `json:"listeners"`
	ListenersError string                `json:"listeners_error"`
}

func (a *accountHandlers) mountServiceReports(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/services/{id}/reports", a.require(true, http.HandlerFunc(a.serviceReports)))
	mux.Handle("PUT /api/v1/services/{id}/reports", a.require(true, http.HandlerFunc(a.saveServiceReports)))
}

func (a *accountHandlers) reportsReady(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := a.serviceID(w, r)
	if ok && a.opts.Reports == nil {
		apiError(w, http.StatusServiceUnavailable, "reports_unavailable")
		return 0, false
	}
	return id, ok
}

func (a *accountHandlers) serviceReports(w http.ResponseWriter, r *http.Request) {
	id, ok := a.reportsReady(w, r)
	if !ok {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	settings, err := a.opts.Reports.For(r.Context(), id)
	if err != nil {
		serviceError(w, err)
		return
	}
	view := ServiceReportsView{Settings: reportSettingsView(settings), Listeners: []ServiceListener{}}
	view.Listeners, view.ListenersError = a.serviceListeners(r.Context(), id)
	replyJSON(w, http.StatusOK, view)
}

// serviceListeners are the listeners the service names on its titles, each once.
func (a *accountHandlers) serviceListeners(ctx context.Context, id int64) ([]ServiceListener, string) {
	out := []ServiceListener{}
	list, err := a.opts.Services.Items(ctx, id, services.ItemFilter{})
	if err != nil {
		var failure services.Failure
		if errors.As(err, &failure) {
			return out, failure.Code
		}
		return out, services.FailUnavailable
	}
	for _, item := range list.Items {
		for _, l := range item.Listeners {
			if !slices.ContainsFunc(out, func(o ServiceListener) bool { return o.ID == l.ID }) {
				out = append(out, ServiceListener{ID: l.ID, Label: l.Label})
			}
		}
	}
	return out, ""
}

func (a *accountHandlers) saveServiceReports(w http.ResponseWriter, r *http.Request) {
	var input ServiceReportSettings
	id, ok := a.reportsReady(w, r)
	if !ok || !readJSON(w, r, &input) {
		return
	}
	settings := listenreport.Settings{Connection: id, Enabled: input.Enabled, Who: map[int64]string{}, Default: input.DefaultListener, Offline: input.Offline}
	for _, match := range input.Who {
		if _, twice := settings.Who[match.Profile]; twice {
			apiError(w, http.StatusBadRequest, "invalid_reports")
			return
		}
		settings.Who[match.Profile] = match.Listener
	}
	switch err := a.opts.Reports.Save(r.Context(), settings); {
	case errors.Is(err, listenreport.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_reports")
	case err != nil:
		serviceError(w, err)
	default:
		replyJSON(w, http.StatusOK, reportSettingsView(settings))
	}
}

func reportSettingsView(s listenreport.Settings) ServiceReportSettings {
	out := ServiceReportSettings{Enabled: s.Enabled, Who: []ServiceReportMatch{}, DefaultListener: s.Default, Offline: s.Offline}
	for profile, listener := range s.Who {
		out.Who = append(out.Who, ServiceReportMatch{Profile: profile, Listener: listener})
	}
	slices.SortFunc(out.Who, func(a, b ServiceReportMatch) int { return int(a.Profile - b.Profile) })
	return out
}
