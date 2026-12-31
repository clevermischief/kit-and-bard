package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/library"
)

type annotationSource interface {
	Annotations(context.Context) (library.Annotations, error)
	Annotation(context.Context, string) (library.Annotation, error)
	SaveAnnotation(context.Context, library.Annotation) (library.Annotation, error)
}
type AnnotationRequest struct {
	Visibility *string `json:"visibility"`
	Pinned     *bool   `json:"pinned"`
	Notes      *string `json:"notes"`
	Revision   *int64  `json:"revision"`
}

func (a *accountHandlers) annotations(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	source, ok := a.opts.Library.(annotationSource)
	if !ok {
		apiError(w, 503, "annotations_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := source.Annotations(ctx)
	if err != nil {
		annotationError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	replyJSON(w, 200, result)
}
func (a *accountHandlers) saveAnnotation(w http.ResponseWriter, r *http.Request) {
	var input AnnotationRequest
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	if input.Visibility == nil || input.Pinned == nil || input.Notes == nil || input.Revision == nil {
		apiError(w, 400, "invalid_card_annotation")
		return
	}
	record := library.Annotation{Visibility: *input.Visibility, CardID: r.PathValue("id"), Pinned: *input.Pinned, Notes: *input.Notes, Revision: *input.Revision}
	if !library.ValidAnnotation(record) {
		annotationError(w, library.ErrAnnotationInvalid)
		return
	}
	source, ok := a.opts.Library.(annotationSource)
	if !ok {
		apiError(w, 503, "annotations_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := source.SaveAnnotation(ctx, record)
	if err != nil {
		annotationError(w, err)
		return
	}
	replyJSON(w, 200, result)
}
func annotationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrAnnotationConflict):
		apiError(w, 409, "card_annotation_changed")
	case errors.Is(err, library.ErrAnnotationInvalid):
		apiError(w, 400, "invalid_card_annotation")
	case errors.Is(err, library.ErrCardMissing):
		apiError(w, 404, "card_not_available")
	default:
		apiError(w, 503, "annotations_unavailable")
	}
}

func (a *accountHandlers) annotation(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	source, ok := a.opts.Library.(annotationSource)
	if !ok {
		apiError(w, 503, "annotations_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := source.Annotation(ctx, r.PathValue("id"))
	if err != nil {
		annotationError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	replyJSON(w, 200, result)
}
