package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"kitandbard/internal/cardhistory"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

type BuilderHistory interface {
	Timeline(context.Context, string) (studio.Timeline, error)
	CompareEditions(context.Context, string, studio.CompareRequest) (cardhistory.Comparison, error)
	RestoreEdition(context.Context, string, cardhistory.Selection, bool) (cardhistory.Preview, error)
}

func (a *accountHandlers) mountCardHistory(mux *http.ServeMux) {
	const root = "/api/v1/builder/library/{id}/history"
	mux.Handle("GET "+root, a.require(true, http.HandlerFunc(a.cardTimeline)))
	mux.Handle("POST "+root+"/compare", a.require(true, http.HandlerFunc(a.cardCompare)))
	mux.Handle("POST "+root+"/preview", a.require(true, http.HandlerFunc(a.cardPreview)))
	mux.Handle("POST "+root+"/restore", a.require(true, http.HandlerFunc(a.cardRestore)))
}

func (a *accountHandlers) cardTimeline(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	v, err := a.opts.Builder.Timeline(r.Context(), r.PathValue("id"))
	if err != nil {
		historyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, v)
}

func (a *accountHandlers) cardCompare(w http.ResponseWriter, r *http.Request) {
	var in studio.CompareRequest
	if !a.builderReady(w) || !readJSON(w, r, &in) {
		return
	}
	v, err := a.opts.Builder.CompareEditions(r.Context(), r.PathValue("id"), in)
	if err != nil {
		historyError(w, err)
		return
	}
	art := map[string]string{}
	a.historyImages(art, map[string]any(v.Before))
	a.historyImages(art, map[string]any(v.After))
	replyCompressedJSON(w, r, http.StatusOK, struct {
		cardhistory.Comparison
		Images map[string]string `json:"images"`
	}{v, art})
}

func (a *accountHandlers) historyImages(out map[string]string, v any) {
	switch n := v.(type) {
	case map[string]any:
		for k, val := range n {
			s, _ := val.(string)
			url := ""
			switch k {
			case "imageL", "imageM", "imageS":
				url = a.coverURL(s, "")
			case "icon16x16":
				url = a.artworkURL(yoto.IconImageURL(s), "")
			case "iconUrl16x16":
				url = a.artworkURL(s, "")
			}
			if url != "" {
				out[s] = url
			}
			a.historyImages(out, val)
		}
	case []any:
		for _, val := range n {
			a.historyImages(out, val)
		}
	}
}

func (a *accountHandlers) cardPreview(w http.ResponseWriter, r *http.Request) {
	a.restoreRequest(w, r, false)
}

func (a *accountHandlers) cardRestore(w http.ResponseWriter, r *http.Request) {
	a.restoreRequest(w, r, true)
}

func (a *accountHandlers) restoreRequest(w http.ResponseWriter, r *http.Request, apply bool) {
	var in cardhistory.Selection
	if !a.builderReady(w) || !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	v, err := a.opts.Builder.RestoreEdition(ctx, r.PathValue("id"), in, apply)
	if err != nil {
		historyError(w, err)
		return
	}
	if apply || slices.ContainsFunc(v.Changes, func(c cardhistory.Change) bool { return c.Blocked }) {
		replyCompressedJSON(w, r, http.StatusOK, v)
		return
	}
	images := map[string]string{}
	a.historyImages(images, map[string]any(v.Body))
	for _, c := range v.Changes {
		var current any
		if len(c.Path) > 0 && json.Unmarshal(c.Current, &current) == nil {
			a.historyImages(images, map[string]any{c.Path[len(c.Path)-1]: current})
		}
	}
	replyCompressedJSON(w, r, http.StatusOK, struct {
		cardhistory.Preview
		Result cardhistory.Document `json:"result"`
		Images map[string]string    `json:"images"`
	}{v, v.Body, images})
}

func historyError(w http.ResponseWriter, err error) {
	if errors.Is(err, studio.ErrNotFound) {
		apiError(w, http.StatusNotFound, "card_revision_not_found")
		return
	}
	builderError(w, err)
}
