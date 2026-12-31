package server

import (
	"context"
	"kitandbard/internal/library"
	"net/http"
	"time"
)

type visibilitySource interface {
	SaveVisibility(context.Context, library.VisibilityChange) (library.Annotations, error)
}

func (a *accountHandlers) saveCardVisibility(w http.ResponseWriter, r *http.Request) {
	var change library.VisibilityChange
	if !readJSON(w, r, &change) || !a.libraryAccess(w, r) {
		return
	}
	if !library.ValidVisibilityChange(change) {
		annotationError(w, library.ErrAnnotationInvalid)
		return
	}
	source, ok := a.opts.Library.(visibilitySource)
	if !ok {
		apiError(w, 503, "annotations_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := source.SaveVisibility(ctx, change)
	if err != nil {
		annotationError(w, err)
		return
	}
	replyJSON(w, 200, result)
}
