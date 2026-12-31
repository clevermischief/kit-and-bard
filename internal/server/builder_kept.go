package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/studio"
)

// BuilderKept makes a file kept in Studio files fit a card: it lays the file out as
// pieces and plays a short sample of a change. The pieces are made by the copy jobs. The
// builder offers it when the server has Studio files and FFmpeg.
type BuilderKept interface {
	Fitting() bool
	FitOffered(ctx context.Context) bool
	PlanKept(ctx context.Context, media int64, layout string, target, tempo int) (studio.KeptPlan, error)
	SampleKept(ctx context.Context, media int64, at float64, tempo int) ([]byte, error)
}

// BuilderKeptPiece is one piece of a kept file as it would be made: where it starts in the
// file and how much of the file it takes, in seconds, how long it plays for at the speed
// asked for, and about how big it will be.
type BuilderKeptPiece struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	// Title, Parts and OfPart are as a copied title's, for a file with chapter marks:
	// the chapter's own title, the chapters the piece holds, and which of how many pieces of
	// one long chapter it is.
	Title   string  `json:"title"`
	Parts   []int   `json:"parts"`
	OfPart  []int   `json:"of_part"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Plays   float64 `json:"plays"`
	Bytes   int64   `json:"bytes"`
}

// BuilderKeptPlan is a kept file laid out as pieces: its name, its own length and size, and
// the pieces for a layout at a speed in hundredths of the recorded one.
type BuilderKeptPlan struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	Bytes   int64   `json:"bytes"`
	Layout  string  `json:"layout"`
	Tempo   int     `json:"tempo"`
	// Chapters is how many chapters the file's own marks give; 0 when it has none.
	Chapters int                `json:"chapters"`
	Pieces   []BuilderKeptPiece `json:"pieces"`
}

// keptWait bounds a plan or a sample: reading a long file's length, or waiting behind a
// piece being made.
const keptWait = 45 * time.Second

func (a *accountHandlers) mountBuilderKept(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/builder/kept/{id}/plan", a.require(true, http.HandlerFunc(a.builderKeptPlan)))
	mux.Handle("GET /api/v1/builder/kept/{id}/sample", a.require(true, http.HandlerFunc(a.builderKeptSample)))
}

// builderFitting reports whether a new file can be kept and made to fit now.
func (a *accountHandlers) builderFitting(ctx context.Context) bool {
	kept, ok := a.opts.Builder.(BuilderKept)
	return ok && kept.FitOffered(ctx)
}

func (a *accountHandlers) builderKept(w http.ResponseWriter) (BuilderKept, bool) {
	kept, ok := a.opts.Builder.(BuilderKept)
	if !a.builderReady(w) {
		return nil, false
	}
	if !ok {
		apiError(w, http.StatusServiceUnavailable, "fit_unavailable")
	}
	return kept, ok
}

// keptQuery reads the kept file's id from the path and a whole number from each named query
// value, 0 when it is not given.
func keptQuery(r *http.Request, names ...string) (int64, []int, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, nil, false
	}
	values := make([]int, len(names))
	for i, name := range names {
		raw := r.URL.Query().Get(name)
		if raw == "" {
			continue
		}
		if values[i], err = strconv.Atoi(raw); err != nil || values[i] < 0 {
			return 0, nil, false
		}
	}
	return id, values, true
}

// builderKeptPlan lays a kept file out for ?layout=, ?tempo= and, for chunks, ?target=
// seconds.
func (a *accountHandlers) builderKeptPlan(w http.ResponseWriter, r *http.Request) {
	kept, ok := a.builderKept(w)
	if !ok {
		return
	}
	id, values, ok := keptQuery(r, "target", "tempo")
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), keptWait)
	defer cancel()
	plan, err := kept.PlanKept(ctx, id, r.URL.Query().Get("layout"), values[0], values[1])
	if err != nil {
		copyError(w, err)
		return
	}
	out := BuilderKeptPlan{Name: plan.Name, Seconds: plan.Seconds, Bytes: plan.Bytes, Layout: plan.Layout, Tempo: plan.Tempo,
		Chapters: plan.Chapters, Pieces: make([]BuilderKeptPiece, 0, len(plan.Pieces))}
	for _, p := range plan.Pieces {
		piece := BuilderKeptPiece{ID: p.ID, Number: p.Number, Title: p.Title, Parts: p.Parts, OfPart: []int{}, Start: p.Start,
			Seconds: p.Seconds, Plays: p.Seconds * 100 / float64(plan.Tempo), Bytes: p.Bytes}
		if piece.Parts == nil {
			piece.Parts = []int{}
		}
		if p.OfPart != [2]int{} {
			piece.OfPart = []int{p.OfPart[0], p.OfPart[1]}
		}
		out.Pieces = append(out.Pieces, piece)
	}
	replyJSON(w, http.StatusOK, out)
}

// builderKeptSample plays a short stretch of a kept file from ?at= seconds at ?tempo=, as
// the piece would sound. It is made for this request and kept nowhere.
func (a *accountHandlers) builderKeptSample(w http.ResponseWriter, r *http.Request) {
	kept, ok := a.builderKept(w)
	if !ok {
		return
	}
	id, values, ok := keptQuery(r, "at", "tempo")
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), keptWait)
	defer cancel()
	sample, err := kept.SampleKept(ctx, id, float64(values[0]), values[1])
	if err != nil {
		copyError(w, err)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(sample)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(sample)
}

// keptError answers a failure to read or change a kept file as a short code. It reports
// whether err was one.
func keptError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, studio.ErrNoFit):
		apiError(w, http.StatusServiceUnavailable, "fit_unavailable")
	case errors.Is(err, studio.ErrKeptGone):
		apiError(w, http.StatusNotFound, "kept_not_found")
	case errors.Is(err, studio.ErrNotAudio):
		apiError(w, http.StatusUnprocessableEntity, "kept_not_audio")
	case errors.Is(err, context.DeadlineExceeded):
		apiError(w, http.StatusServiceUnavailable, "fit_busy") // behind a piece being made: ask again
	default:
		return false
	}
	return true
}
