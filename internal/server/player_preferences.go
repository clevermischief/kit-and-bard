package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/players"
)

type PlayerPreference struct {
	HistoryPaused bool   `json:"history_paused"`
	ShellColour   string `json:"shell_colour"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Alias         string `json:"alias"`
	Hidden        bool   `json:"hidden"`
}

type PlayerPreferences struct {
	Revision int64              `json:"revision"`
	Players  []PlayerPreference `json:"players"`
}

type PlayerPreferenceUpdate struct {
	HistoryPaused *bool   `json:"history_paused"`
	ShellColour   *string `json:"shell_colour"`
	ID            string  `json:"id"`
	Alias         string  `json:"alias"`
	Hidden        bool    `json:"hidden"`
}

type PlayerPreferencesRequest struct {
	Revision *int64                   `json:"revision"`
	Players  []PlayerPreferenceUpdate `json:"players"`
}

func (a *accountHandlers) playerPreferences(w http.ResponseWriter, r *http.Request) {
	if a.opts.PlayerSettings == nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	collection, err := a.opts.PlayerSettings.Preferences(ctx)
	if err != nil {
		preferenceError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, preferenceView(collection))
}

func (a *accountHandlers) savePlayerPreferences(w http.ResponseWriter, r *http.Request) {
	if a.opts.PlayerSettings == nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	var input PlayerPreferencesRequest
	if !readJSON(w, r, &input) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 || input.Players == nil || len(input.Players) > 100 {
		preferenceError(w, players.ErrInvalid)
		return
	}
	change := players.Change{Revision: *input.Revision, Players: make([]players.Preference, 0, len(input.Players))}
	for _, row := range input.Players {
		change.Players = append(change.Players, players.Preference{ID: row.ID, Alias: row.Alias, Hidden: row.Hidden, ShellColour: row.ShellColour, HistoryPaused: row.HistoryPaused})
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	collection, err := a.opts.PlayerSettings.SavePreferences(ctx, change)
	if err != nil {
		preferenceError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, preferenceView(collection))
}

func preferenceView(collection players.Collection) PlayerPreferences {
	result := PlayerPreferences{Revision: collection.Revision, Players: []PlayerPreference{}}
	for _, record := range players.Ordered(collection.Players) {
		if record.Active {
			result.Players = append(result.Players, PlayerPreference{ID: record.ID, Name: record.Name, Alias: record.Alias, Hidden: record.Hidden, ShellColour: players.ShellColour(record.ShellColour), HistoryPaused: record.HistoryPaused})
		}
	}
	return result
}

func preferenceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, players.ErrConflict):
		apiError(w, http.StatusConflict, "player_preferences_changed")
	case errors.Is(err, players.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_player_preferences")
	default:
		apiError(w, http.StatusServiceUnavailable, "player_preferences_unavailable")
	}
}
