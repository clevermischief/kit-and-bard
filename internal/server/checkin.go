package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/checkin"
)

// CheckinSource provides read/write access to the opt-in anonymous weekly check-in.
type CheckinSource interface {
	Status(ctx context.Context) (checkin.Status, error)
	SetEnabled(ctx context.Context, enabled bool) (checkin.Status, error)
}

// CheckinStatus is the public JSON view of the opt-in anonymous weekly check-in.
type CheckinStatus struct {
	Enabled            bool   `json:"enabled"`
	EndpointConfigured bool   `json:"endpoint_configured"`
	LastSentAt         int64  `json:"last_sent_at"`
	LastStatus         string `json:"last_status"`
	LastPayloadJSON    string `json:"last_payload_json"`
	PreviewJSON        string `json:"preview_json"`
	WorkerURL          string `json:"worker_url"`
}

// CheckinUpdateRequest enables or disables the opt-in anonymous weekly check-in.
type CheckinUpdateRequest struct {
	Enabled bool `json:"enabled"`
}

func (a *accountHandlers) systemCheckin(w http.ResponseWriter, r *http.Request) {
	if a.opts.Checkin == nil {
		apiError(w, http.StatusServiceUnavailable, "checkin_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status, err := a.opts.Checkin.Status(ctx)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, CheckinStatus(status))
}

func (a *accountHandlers) saveSystemCheckin(w http.ResponseWriter, r *http.Request) {
	if a.opts.Checkin == nil {
		apiError(w, http.StatusServiceUnavailable, "checkin_unavailable")
		return
	}
	var input CheckinUpdateRequest
	if !readJSON(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	status, err := a.opts.Checkin.SetEnabled(ctx, input.Enabled)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "checkin_not_saved")
		return
	}
	replyJSON(w, http.StatusOK, CheckinStatus(status))
}
