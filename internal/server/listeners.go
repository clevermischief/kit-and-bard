package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"kitandbard/internal/listeners"
)

// ListenerSource is the listener service.
type ListenerSource interface {
	Overview(context.Context) (listeners.Overview, error)
	Create(context.Context, listeners.Listener) (listeners.Listener, error)
	Update(context.Context, listeners.Listener) (listeners.Listener, error)
	Delete(context.Context, int64) error
	SaveCard(context.Context, listeners.ListenerCard) (listeners.ListenerCard, error)
}

// ListenerOverview is every profile and saved card, with the limits the editor shows.
type ListenerOverview struct {
	Listeners     []listeners.Listener     `json:"listeners"`
	Cards         []listeners.ListenerCard `json:"cards"`
	MaxProfiles   int                      `json:"max_profiles"`
	MaxFavourites int                      `json:"max_favourites"`
}

// ListenerInput creates (revision 0) or updates a profile.
type ListenerInput struct {
	Name     string   `json:"name"`
	Colour   string   `json:"colour"`
	Players  []string `json:"players"`
	Revision int64    `json:"revision"`
}

// ListenerCardInput replaces one card's listener favourites and star rating.
type ListenerCardInput struct {
	Listeners []int64 `json:"listeners"`
	Stars     int     `json:"stars"`
	Revision  int64   `json:"revision"`
}

func (a *accountHandlers) mountListeners(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/listeners", a.require(true, http.HandlerFunc(a.listenerOverview)))
	mux.Handle("POST /api/v1/listeners", a.require(true, http.HandlerFunc(a.createListener)))
	mux.Handle("PUT /api/v1/listeners/{id}", a.require(true, http.HandlerFunc(a.updateListener)))
	mux.Handle("DELETE /api/v1/listeners/{id}", a.require(true, http.HandlerFunc(a.deleteListener)))
	mux.Handle("PUT /api/v1/cards/{id}/listeners", a.require(true, http.HandlerFunc(a.saveListenerCard)))
}

func (a *accountHandlers) listenersReady(w http.ResponseWriter) bool {
	if a.opts.Listeners == nil {
		apiError(w, http.StatusServiceUnavailable, "listeners_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) listenerOverview(w http.ResponseWriter, r *http.Request) {
	if !a.listenersReady(w) {
		return
	}
	overview, err := a.opts.Listeners.Overview(r.Context())
	if err != nil {
		listenerError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, ListenerOverview{Listeners: overview.Listeners, Cards: overview.Cards, MaxProfiles: listeners.MaxProfiles, MaxFavourites: listeners.MaxFavourites})
}

func (a *accountHandlers) createListener(w http.ResponseWriter, r *http.Request) {
	var input ListenerInput
	if !a.listenersReady(w) || !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Listeners.Create(r.Context(), listeners.Listener{Name: input.Name, Colour: input.Colour, Players: input.Players})
	if err != nil {
		listenerError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, saved)
}

func (a *accountHandlers) updateListener(w http.ResponseWriter, r *http.Request) {
	id, ok := a.listenerID(w, r)
	var input ListenerInput
	if !ok || !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Listeners.Update(r.Context(), listeners.Listener{ID: id, Name: input.Name, Colour: input.Colour, Players: input.Players, Revision: input.Revision})
	if err != nil {
		listenerError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, saved)
}

func (a *accountHandlers) deleteListener(w http.ResponseWriter, r *http.Request) {
	id, ok := a.listenerID(w, r)
	if !ok {
		return
	}
	if err := a.opts.Listeners.Delete(r.Context(), id); err != nil {
		listenerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) saveListenerCard(w http.ResponseWriter, r *http.Request) {
	var input ListenerCardInput
	if !a.listenersReady(w) || !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Listeners.SaveCard(r.Context(), listeners.ListenerCard{CardID: r.PathValue("id"), Listeners: input.Listeners, Stars: input.Stars, Revision: input.Revision})
	if err != nil {
		listenerError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, saved)
}

func (a *accountHandlers) listenerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.listenersReady(w) {
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "listener_not_found")
		return 0, false
	}
	return id, true
}

func listenerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, listeners.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_listener")
	case errors.Is(err, listeners.ErrNotFound):
		apiError(w, http.StatusNotFound, "listener_not_found")
	case errors.Is(err, listeners.ErrConflict):
		apiError(w, http.StatusConflict, "listener_changed")
	case errors.Is(err, listeners.ErrTooMany):
		apiError(w, http.StatusConflict, "too_many_listeners")
	case errors.Is(err, listeners.ErrFull):
		apiError(w, http.StatusConflict, "too_many_favourites")
	case errors.Is(err, listeners.ErrCard):
		apiError(w, http.StatusNotFound, "card_not_available")
	default:
		apiError(w, http.StatusServiceUnavailable, "listeners_unavailable")
	}
}
