package server

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"net/http"
	"strconv"

	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
)

// BuilderDrawings keeps Pixel Lab's drawings on this server.
type BuilderDrawings interface {
	Drawings(ctx context.Context) ([]studio.Drawing, error)
	Drawing(ctx context.Context, id int64) (studio.Drawing, error)
	CreateDrawing(ctx context.Context, d studio.Drawing) (studio.Drawing, error)
	UpdateDrawing(ctx context.Context, d studio.Drawing) (studio.Drawing, error)
	DeleteDrawing(ctx context.Context, id, revision int64) error
}

// BuilderDrawingLayer is one layer; Pixels is standard base64 of Side×Side RGBA.
type BuilderDrawingLayer struct {
	ID      string  `json:"id"`
	Visible bool    `json:"visible"`
	Opacity float64 `json:"opacity"`
	Pixels  string  `json:"pixels"`
}

// BuilderDrawingInput creates a drawing, or replaces one at Revision. Kind is "still" (or
// "") with Layers and Preview, the flattened picture as standard base64 RGBA; or "moving"
// with GIF, its 16×16 GIF in standard base64, and no layers or preview.
type BuilderDrawingInput struct {
	Revision int64                 `json:"revision"`
	Name     string                `json:"name"`
	Kind     string                `json:"kind,omitempty"`
	GIF      string                `json:"gif,omitempty"`
	Side     int                   `json:"side"`
	Active   int                   `json:"active"`
	Layers   []BuilderDrawingLayer `json:"layers"`
	Preview  string                `json:"preview"`
}

// BuilderDrawingSummary is a drawing in the list; Preview is a PNG data: URL.
type BuilderDrawingSummary struct {
	ID        int64  `json:"id"`
	Revision  int64  `json:"revision"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	UpdatedAt int64  `json:"updated_at"`
	Preview   string `json:"preview"`
}

type BuilderDrawingList struct {
	Drawings []BuilderDrawingSummary `json:"drawings"`
	Max      int                     `json:"max"`
}

// BuilderDrawing is one drawing with its layers, or a moving one with its GIF ("" otherwise).
type BuilderDrawing struct {
	ID        int64                 `json:"id"`
	Revision  int64                 `json:"revision"`
	Name      string                `json:"name"`
	Kind      string                `json:"kind"`
	GIF       string                `json:"gif"`
	UpdatedAt int64                 `json:"updated_at"`
	Preview   string                `json:"preview"`
	Side      int                   `json:"side"`
	Active    int                   `json:"active"`
	Layers    []BuilderDrawingLayer `json:"layers"`
}

func (a *accountHandlers) mountDrawings(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/builder/drawings", a.require(true, http.HandlerFunc(a.builderDrawings)))
	mux.Handle("POST /api/v1/builder/drawings", a.require(true, http.HandlerFunc(a.createBuilderDrawing)))
	mux.Handle("GET /api/v1/builder/drawings/{id}", a.require(true, http.HandlerFunc(a.builderDrawing)))
	mux.Handle("PUT /api/v1/builder/drawings/{id}", a.require(true, http.HandlerFunc(a.updateBuilderDrawing)))
	mux.Handle("DELETE /api/v1/builder/drawings/{id}", a.require(true, http.HandlerFunc(a.deleteBuilderDrawing)))
}

func (a *accountHandlers) builderDrawings(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	list, err := a.opts.Builder.Drawings(r.Context())
	if err != nil {
		drawingError(w, err)
		return
	}
	view := BuilderDrawingList{Drawings: make([]BuilderDrawingSummary, 0, len(list)), Max: studio.MaxDrawings}
	for _, d := range list {
		view.Drawings = append(view.Drawings, drawingSummary(d))
	}
	replyJSON(w, http.StatusOK, view)
}

func (a *accountHandlers) builderDrawing(w http.ResponseWriter, r *http.Request) {
	id, ok := drawingID(w, r)
	if !ok || !a.builderReady(w) {
		return
	}
	d, err := a.opts.Builder.Drawing(r.Context(), id)
	if err != nil {
		drawingError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, drawingView(d))
}

func (a *accountHandlers) createBuilderDrawing(w http.ResponseWriter, r *http.Request) {
	d, ok := a.readDrawing(w, r)
	if !ok {
		return
	}
	saved, err := a.opts.Builder.CreateDrawing(r.Context(), d)
	if err != nil {
		drawingError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, drawingView(saved))
}

func (a *accountHandlers) updateBuilderDrawing(w http.ResponseWriter, r *http.Request) {
	id, ok := drawingID(w, r)
	if !ok {
		return
	}
	d, ok := a.readDrawing(w, r)
	if !ok {
		return
	}
	d.ID = id
	saved, err := a.opts.Builder.UpdateDrawing(r.Context(), d)
	if err != nil {
		drawingError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, drawingView(saved))
}

func (a *accountHandlers) deleteBuilderDrawing(w http.ResponseWriter, r *http.Request) {
	id, ok := drawingID(w, r)
	if !ok || !a.builderReady(w) {
		return
	}
	revision, err := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if err != nil || revision < 1 {
		apiError(w, http.StatusBadRequest, "drawing_invalid")
		return
	}
	if err := a.opts.Builder.DeleteDrawing(r.Context(), id, revision); err != nil {
		drawingError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readDrawing decodes a drawing from the request; bad base64 is drawing_invalid.
func (a *accountHandlers) readDrawing(w http.ResponseWriter, r *http.Request) (studio.Drawing, bool) {
	var in BuilderDrawingInput
	if !a.builderReady(w) || !readJSON(w, r, &in) {
		return studio.Drawing{}, false
	}
	d := studio.Drawing{Revision: in.Revision, Name: in.Name, Kind: in.Kind, Doc: studio.DrawingDoc{Side: in.Side, Active: in.Active}}
	var err error
	if d.Doc.GIF, err = base64.StdEncoding.DecodeString(in.GIF); err != nil {
		apiError(w, http.StatusBadRequest, "drawing_invalid")
		return studio.Drawing{}, false
	}
	if d.Preview, err = base64.StdEncoding.DecodeString(in.Preview); err != nil || len(in.Layers) > studio.MaxLayers {
		apiError(w, http.StatusBadRequest, "drawing_invalid")
		return studio.Drawing{}, false
	}
	for _, l := range in.Layers {
		px, err := base64.StdEncoding.DecodeString(l.Pixels)
		if err != nil || math.IsNaN(l.Opacity) {
			apiError(w, http.StatusBadRequest, "drawing_invalid")
			return studio.Drawing{}, false
		}
		d.Doc.Layers = append(d.Doc.Layers, studio.DrawingLayer{ID: l.ID, Visible: l.Visible, Opacity: l.Opacity, Pixels: px})
	}
	return d, true
}

func drawingID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "drawing_not_found")
		return 0, false
	}
	return id, true
}

func drawingSummary(d studio.Drawing) BuilderDrawingSummary {
	view := BuilderDrawingSummary{ID: d.ID, Revision: d.Revision, Name: d.Name, Kind: d.Kind, UpdatedAt: d.UpdatedAt.UnixMilli()}
	if png, err := icons.EncodePNG(d.Preview, icons.Side); err == nil {
		view.Preview = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return view
}

func drawingView(d studio.Drawing) BuilderDrawing {
	s := drawingSummary(d)
	view := BuilderDrawing{ID: s.ID, Revision: s.Revision, Name: s.Name, Kind: s.Kind, GIF: base64.StdEncoding.EncodeToString(d.Doc.GIF),
		UpdatedAt: s.UpdatedAt, Preview: s.Preview,
		Side: d.Doc.Side, Active: d.Doc.Active, Layers: make([]BuilderDrawingLayer, 0, len(d.Doc.Layers))}
	for _, l := range d.Doc.Layers {
		view.Layers = append(view.Layers, BuilderDrawingLayer{ID: l.ID, Visible: l.Visible, Opacity: l.Opacity,
			Pixels: base64.StdEncoding.EncodeToString(l.Pixels)})
	}
	return view
}

func drawingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studio.ErrNotFound):
		apiError(w, http.StatusNotFound, "drawing_not_found")
	case errors.Is(err, studio.ErrConflict):
		apiError(w, http.StatusConflict, "drawing_changed")
	case errors.Is(err, studio.ErrInvalid):
		apiError(w, http.StatusBadRequest, "drawing_invalid")
	case errors.Is(err, studio.ErrDrawingsFull):
		apiError(w, http.StatusConflict, "drawings_full")
	default:
		builderError(w, err)
	}
}
