package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"kitandbard/internal/services"
	"kitandbard/internal/studio"
)

// BuilderCopies copies a connected title's audio onto a draft's tracks. The builder
// offers it when the Studio module has connected services.
type BuilderCopies interface {
	Plan(ctx context.Context, service int64, item, layout string, target int) (studio.Plan, error)
	StartCopy(req studio.CopyRequest) (studio.CopyJob, error)
	CopyState(id string) (studio.CopyJob, error)
	RetryCopy(id string, pieces []string) (studio.CopyJob, error)
	CancelCopy(id string) (studio.CopyJob, error)
}

func (a *accountHandlers) mountBuilderCopies(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/builder/copies/plan", a.require(true, http.HandlerFunc(a.builderCopyPlan)))
	mux.Handle("POST /api/v1/builder/copies", a.require(true, http.HandlerFunc(a.startBuilderCopy)))
	mux.Handle("GET /api/v1/builder/copies/{id}", a.require(true, http.HandlerFunc(a.builderCopyState)))
	mux.Handle("POST /api/v1/builder/copies/{id}/retry", a.require(true, http.HandlerFunc(a.retryBuilderCopy)))
	mux.Handle("POST /api/v1/builder/copies/{id}/cancel", a.require(true, http.HandlerFunc(a.cancelBuilderCopy)))
}

func (a *accountHandlers) builderCopies(w http.ResponseWriter) (BuilderCopies, bool) {
	copies, ok := a.opts.Builder.(BuilderCopies)
	if !a.builderReady(w) {
		return nil, false
	}
	if !ok {
		apiError(w, http.StatusServiceUnavailable, "copy_unavailable")
	}
	return copies, ok
}

// builderCopyPlan lays a title's originals out as pieces for ?service=, ?item=, ?layout=
// and, for chunks, ?target= seconds.
func (a *accountHandlers) builderCopyPlan(w http.ResponseWriter, r *http.Request) {
	copies, ok := a.builderCopies(w)
	if !ok {
		return
	}
	query := r.URL.Query()
	service, errService := strconv.ParseInt(query.Get("service"), 10, 64)
	target, errTarget := strconv.Atoi(query.Get("target"))
	if query.Get("target") == "" {
		target, errTarget = 0, nil
	}
	if errService != nil || errTarget != nil || service < 1 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	plan, err := copies.Plan(r.Context(), service, query.Get("item"), query.Get("layout"), target)
	if err != nil {
		copyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, builderCopyPlan(plan))
}

func (a *accountHandlers) startBuilderCopy(w http.ResponseWriter, r *http.Request) {
	var input BuilderCopyRequest
	copies, ok := a.builderCopies(w)
	if !ok || !readJSON(w, r, &input) {
		return
	}
	job, err := copies.StartCopy(studio.CopyRequest{Service: input.Service, Item: input.Item, Media: input.Media, Tempo: input.Tempo, Layout: input.Layout, Target: input.Target,
		Loudnorm: input.Loudnorm, Pieces: input.Pieces})
	if err != nil {
		copyError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, builderCopyJob(job))
}

func (a *accountHandlers) builderCopyState(w http.ResponseWriter, r *http.Request) {
	copies, ok := a.builderCopies(w)
	if !ok {
		return
	}
	job, err := copies.CopyState(r.PathValue("id"))
	if err != nil {
		copyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, builderCopyJob(job))
}

func (a *accountHandlers) retryBuilderCopy(w http.ResponseWriter, r *http.Request) {
	var input BuilderCopyRetry
	copies, ok := a.builderCopies(w)
	if !ok || !readJSON(w, r, &input) {
		return
	}
	job, err := copies.RetryCopy(r.PathValue("id"), input.Pieces)
	if err != nil {
		copyError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, builderCopyJob(job))
}

func (a *accountHandlers) cancelBuilderCopy(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	copies, ok := a.builderCopies(w)
	if !ok || !readJSON(w, r, &input) {
		return
	}
	job, err := copies.CancelCopy(r.PathValue("id"))
	if err != nil {
		copyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, builderCopyJob(job))
}

// copyError answers a copy's failure as a short code: the service's as "service_" and its
// reason, the builder's as the builder answers them.
func copyError(w http.ResponseWriter, err error) {
	var failure services.Failure
	switch {
	case keptError(w, err):
	case errors.Is(err, studio.ErrNoCopy):
		apiError(w, http.StatusServiceUnavailable, "copy_unavailable")
	case errors.Is(err, studio.ErrNeedsFFmpeg):
		apiError(w, http.StatusConflict, studio.FailNeedsCut) // a title that must be cut or converted, on a server without FFmpeg
	case errors.Is(err, studio.ErrCopyUnknown):
		apiError(w, http.StatusNotFound, "copy_unknown") // start it again: the server may have restarted
	case errors.As(err, &failure), errors.Is(err, services.ErrInvalid), errors.Is(err, services.ErrNotFound):
		serviceError(w, err)
	default:
		builderError(w, err)
	}
}
