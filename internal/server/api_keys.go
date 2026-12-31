package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"kitandbard/internal/apikey"
)

// KeySource is the API key service: the parent's editing and a key's use.
// A jukebox is one preset of a key.
type KeySource interface {
	KeyEditor
	KeyAccess
}

// KeyEditor is what Settings > API keys does.
type KeyEditor interface {
	List(context.Context) ([]apikey.Key, error)
	Create(context.Context, apikey.Key) (apikey.Key, string, error)
	Update(context.Context, apikey.Key) (apikey.Key, error)
	Rotate(context.Context, int64) (apikey.Key, string, error)
	Delete(context.Context, int64) error
}

// KeyAccess is what a key does: its secret and the client's address, or a cover pass.
type KeyAccess interface {
	Authenticate(ctx context.Context, secret, ip string) (apikey.Key, error)
	ArtAccess(context.Context, string) (apikey.Key, error)
}

// KeyPreset is one starting point and the permissions it switches on.
type KeyPreset struct {
	ID          string   `json:"id"`
	Permissions []string `json:"permissions"`
}

// KeyList is every API key with the limits, permissions and presets the editor shows. Each
// carries its secret when one was kept, so Settings can show or copy it again.
type KeyList struct {
	Keys          []apikey.Key `json:"keys"`
	Permissions   []string     `json:"permissions"`
	Presets       []KeyPreset  `json:"presets"`
	MaxKeys       int          `json:"max_keys"`
	MaxPlayers    int          `json:"max_players"`
	MaxCards      int          `json:"max_cards"`
	MaxOrigins    int          `json:"max_origins"`
	MaxWindows    int          `json:"max_windows"`
	MaxNameLength int          `json:"max_name_length"`
	MaxPeople     int          `json:"max_people"`
}

// KeyInput creates (revision 0) or updates an API key.
type KeyInput struct {
	Name        string           `json:"name"`
	Preset      string           `json:"preset"`
	Permissions []string         `json:"permissions"`
	ExpiresAt   int64            `json:"expires_at"`
	AllPlayers  bool             `json:"all_players"`
	Players     []string         `json:"players"`
	AllCards    bool             `json:"all_cards"`
	Cards       []string         `json:"cards"`
	Schedule    []apikey.Opening `json:"schedule"`
	Paused      bool             `json:"paused"`
	Origins     []string         `json:"origins"`
	People      string           `json:"people"`
	PeopleIDs   []int64          `json:"people_ids"`
	Theme       string           `json:"theme"`
	Revision    int64            `json:"revision"`
}

// KeyLink answers a create or rotate. Secret goes in a client's Authorization header; Page
// is the jukebox page's path, for a key that opens it. Settings lists both again.
type KeyLink struct {
	Key    apikey.Key `json:"key"`
	Secret string     `json:"secret"`
	Page   string     `json:"page"`
}

func (a *accountHandlers) mountKeys(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/keys", a.require(true, http.HandlerFunc(a.listKeys)))
	mux.Handle("POST /api/v1/keys", a.require(true, http.HandlerFunc(a.createKey)))
	mux.Handle("PUT /api/v1/keys/{id}", a.require(true, http.HandlerFunc(a.updateKey)))
	mux.Handle("DELETE /api/v1/keys/{id}", a.require(true, http.HandlerFunc(a.deleteKey)))
	mux.Handle("POST /api/v1/keys/{id}/rotate", a.require(true, http.HandlerFunc(a.rotateKey)))
	a.mountCommandLog(mux)
	a.mountHerald(mux)
}

func keyLink(saved apikey.Key, secret string) KeyLink {
	link := KeyLink{Key: saved, Secret: secret}
	if saved.Allows(apikey.PermPageJukebox) {
		link.Page = jukeboxPagePrefix + secret
	}
	return link
}

func keyPresets() []KeyPreset {
	out := []KeyPreset{}
	for _, id := range apikey.Presets() {
		out = append(out, KeyPreset{ID: id, Permissions: apikey.PresetPermissions(id)})
	}
	return out
}

func (a *accountHandlers) keysReady(w http.ResponseWriter) bool {
	if a.opts.Keys == nil {
		apiError(w, http.StatusServiceUnavailable, "keys_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) listKeys(w http.ResponseWriter, r *http.Request) {
	if !a.keysReady(w) {
		return
	}
	list, err := a.opts.Keys.List(r.Context())
	if err != nil {
		keyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, KeyList{Keys: list, Permissions: apikey.AllPermissions(), Presets: keyPresets(), MaxKeys: apikey.MaxKeys, MaxPlayers: apikey.MaxPlayers,
		MaxCards: apikey.MaxCards, MaxOrigins: apikey.MaxOrigins, MaxWindows: apikey.MaxWindows, MaxNameLength: apikey.MaxNameLength, MaxPeople: apikey.MaxPeople})
}

func (input KeyInput) key(id int64) apikey.Key {
	return apikey.Key{ID: id, Name: input.Name, Preset: input.Preset, Permissions: input.Permissions, ExpiresAt: input.ExpiresAt,
		AllPlayers: input.AllPlayers, Players: input.Players, AllCards: input.AllCards, Cards: input.Cards, Schedule: input.Schedule, Paused: input.Paused, Origins: input.Origins, People: input.People, PeopleIDs: input.PeopleIDs,
		Theme: input.Theme, Revision: input.Revision}
}

func (a *accountHandlers) createKey(w http.ResponseWriter, r *http.Request) {
	var input KeyInput
	if !a.keysReady(w) || !readJSON(w, r, &input) {
		return
	}
	saved, secret, err := a.opts.Keys.Create(r.Context(), input.key(0))
	if err != nil {
		keyError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, keyLink(saved, secret))
}

func (a *accountHandlers) updateKey(w http.ResponseWriter, r *http.Request) {
	id, ok := a.keyID(w, r)
	var input KeyInput
	if !ok || !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Keys.Update(r.Context(), input.key(id))
	if err != nil {
		keyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, saved)
}

func (a *accountHandlers) rotateKey(w http.ResponseWriter, r *http.Request) {
	id, ok := a.keyID(w, r)
	var input struct{}
	if !ok || !readJSON(w, r, &input) {
		return
	}
	saved, secret, err := a.opts.Keys.Rotate(r.Context(), id)
	if err != nil {
		keyError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, keyLink(saved, secret))
}

func (a *accountHandlers) deleteKey(w http.ResponseWriter, r *http.Request) {
	id, ok := a.keyID(w, r)
	if !ok {
		return
	}
	if err := a.opts.Keys.Delete(r.Context(), id); err != nil {
		keyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) keyID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.keysReady(w) {
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "key_not_found")
		return 0, false
	}
	return id, true
}

func keyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, apikey.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_key")
	case errors.Is(err, apikey.ErrNotFound):
		apiError(w, http.StatusNotFound, "key_not_found")
	case errors.Is(err, apikey.ErrConflict):
		apiError(w, http.StatusConflict, "key_changed")
	case errors.Is(err, apikey.ErrTooMany):
		apiError(w, http.StatusConflict, "too_many_keys")
	case errors.Is(err, apikey.ErrCard):
		apiError(w, http.StatusNotFound, "card_not_available")
	default:
		apiError(w, http.StatusServiceUnavailable, "keys_unavailable")
	}
}
