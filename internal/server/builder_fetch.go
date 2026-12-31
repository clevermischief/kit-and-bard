package server

import (
	"context"
	"errors"
	"net/http"

	"kitandbard/internal/studio"
)

// BuilderFetcher fetches a file from a web address into Studio files, for a site
// the parent's browser may not read. The builder offers it while Studio files are kept.
type BuilderFetcher interface {
	FetchOffered(ctx context.Context) bool
	StartFetch(ctx context.Context, address string) (studio.FetchJob, error)
	FetchJob(id string) (studio.FetchJob, error)
	CancelFetch(id string) (studio.FetchJob, error)
}

// BuilderFetchRequest names the one file the parent asked for.
type BuilderFetchRequest struct {
	Address string `json:"address"`
}

// BuilderFetch is a fetch as the page follows it: waiting, fetching, ready (with the file's
// id in Studio files as media) or failed with a code. Total is the file's size as its site
// states it, -1 when it does not and 0 before it answers.
type BuilderFetch struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Name     string `json:"name"`
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Media    int64  `json:"media"`
	Error    string `json:"error"`
}

func (a *accountHandlers) mountBuilderFetch(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/builder/fetches", a.require(true, http.HandlerFunc(a.builderFetchStart)))
	mux.Handle("GET /api/v1/builder/fetches/{id}", a.require(true, http.HandlerFunc(a.builderFetchGet)))
	mux.Handle("POST /api/v1/builder/fetches/{id}/cancel", a.require(true, http.HandlerFunc(a.builderFetchCancel)))
}

// builderFetching reports whether the server fetches and keeps a file now.
func (a *accountHandlers) builderFetching(ctx context.Context) bool {
	fetcher, ok := a.opts.Builder.(BuilderFetcher)
	return ok && fetcher.FetchOffered(ctx)
}

func (a *accountHandlers) builderFetcher(w http.ResponseWriter) (BuilderFetcher, bool) {
	fetcher, ok := a.opts.Builder.(BuilderFetcher)
	if !a.builderReady(w) {
		return nil, false
	}
	if !ok {
		apiError(w, http.StatusServiceUnavailable, "fetch_unavailable")
		return nil, false
	}
	return fetcher, true
}

func builderFetch(job studio.FetchJob) BuilderFetch {
	return BuilderFetch{ID: job.ID, State: job.State, Name: job.Name, Received: job.Received, Total: job.Total, Media: job.Media, Error: job.Error}
}

// builderFetchStart starts fetching the file at the address the parent gave.
func (a *accountHandlers) builderFetchStart(w http.ResponseWriter, r *http.Request) {
	fetcher, ok := a.builderFetcher(w)
	if !ok {
		return
	}
	var in BuilderFetchRequest
	if !readJSON(w, r, &in) {
		return
	}
	job, err := fetcher.StartFetch(r.Context(), in.Address)
	if err != nil {
		fetchError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, builderFetch(job))
}

func (a *accountHandlers) builderFetchGet(w http.ResponseWriter, r *http.Request) {
	fetcher, ok := a.builderFetcher(w)
	if !ok {
		return
	}
	job, err := fetcher.FetchJob(r.PathValue("id"))
	if err != nil {
		fetchError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, builderFetch(job))
}

func (a *accountHandlers) builderFetchCancel(w http.ResponseWriter, r *http.Request) {
	fetcher, ok := a.builderFetcher(w)
	if !ok {
		return
	}
	job, err := fetcher.CancelFetch(r.PathValue("id"))
	if err != nil {
		fetchError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, builderFetch(job))
}

// fetchError answers why a fetch could not be started or found, as a short code.
func fetchError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studio.ErrNoFetch):
		apiError(w, http.StatusServiceUnavailable, "fetch_unavailable")
	case errors.Is(err, studio.ErrInvalid):
		apiError(w, http.StatusBadRequest, studio.FetchFailInvalid)
	case errors.Is(err, studio.ErrFetchBusy):
		apiError(w, http.StatusTooManyRequests, "fetch_busy")
	case errors.Is(err, studio.ErrFetchUnknown):
		apiError(w, http.StatusNotFound, "fetch_unknown") // start it again: the server may have restarted
	default:
		builderError(w, err)
	}
}
