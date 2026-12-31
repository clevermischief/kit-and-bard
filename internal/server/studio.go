package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/library"
)

type StudioSource interface {
	StudioMetadata(context.Context) ([]library.MetadataCard, error)
}

type StudioStatus struct {
	Cards []library.MetadataCard `json:"cards"`
}

func (a *accountHandlers) studioStatus(w http.ResponseWriter, r *http.Request) {
	if a.opts.Studio == nil {
		apiError(w, 503, "studio_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cards, err := a.opts.Studio.StudioMetadata(ctx)
	if err != nil {
		apiError(w, 503, "studio_unavailable")
		return
	}
	replyJSON(w, 200, StudioStatus{Cards: cards})
}
