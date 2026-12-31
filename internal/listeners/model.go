// Package listeners keeps the household's listener profiles, their card favourites and one
// private household star rating per card. Adults set all of it; nothing is inferred
// from History, and History is not attributed to a listener. It lives only in the
// self-hosted Players store and is never sent to Yoto or a hosted service.
package listeners

import (
	"errors"
	"kitandbard/internal/yoto"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bounds.
const (
	MaxProfiles   = 12
	MaxPlayers    = 16  // linked players per profile
	MaxFavourites = 500 // cards per profile
	MaxNameLength = 40
	MaxStars      = 5
)

var (
	ErrInvalid  = errors.New("invalid listener")
	ErrNotFound = errors.New("listener not found")
	ErrConflict = errors.New("listener changed")
	ErrTooMany  = errors.New("too many listeners")
	ErrFull     = errors.New("listener has too many favourites")
	ErrCard     = errors.New("card not in the library")
)

// Listener is one person who uses the players: a display name (a nickname is enough), an
// optional colour and the players they use. No birth date, age or photo.
type Listener struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Colour   string   `json:"colour"` // "" or a shell colour name, shown with its theme token
	Players  []string `json:"players"`
	Revision int64    `json:"revision"`
}

// ListenerCard is one card's listener favourites and household star rating (0 = none). Revision 0
// means it was never saved.
type ListenerCard struct {
	CardID    string  `json:"card_id"`
	Listeners []int64 `json:"listeners"`
	Stars     int     `json:"stars"`
	Revision  int64   `json:"revision"`
}

// Overview is every profile and every card saved here.
type Overview struct {
	Listeners []Listener     `json:"listeners"`
	Cards     []ListenerCard `json:"cards"`
}

// validColour accepts the player shell colour names, so the dashboard paints them with the
// same theme tokens.
func validColour(name string) bool {
	switch name {
	case "sage", "blue", "orange", "purple", "pink", "red", "green", "yellow", "white", "charcoal":
		return true
	}
	return false
}

// clean trims the name and sorts and deduplicates the players. It does not check that the
// players exist; the service does.
func (p Listener) clean() (Listener, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > MaxNameLength || strings.ContainsFunc(p.Name, unicode.IsControl) {
		return Listener{}, ErrInvalid
	}
	if p.Colour != "" && !validColour(p.Colour) {
		return Listener{}, ErrInvalid
	}
	players := slices.Clone(p.Players)
	slices.Sort(players)
	players = slices.Compact(players)
	if len(players) > MaxPlayers || slices.ContainsFunc(players, func(id string) bool { return id == "" || len(id) > 128 }) {
		return Listener{}, ErrInvalid
	}
	if players == nil {
		players = []string{}
	}
	p.Players = players
	return p, nil
}

func (c ListenerCard) clean() (ListenerCard, error) {
	if !yoto.ValidCardID(c.CardID) || c.Stars < 0 || c.Stars > MaxStars || c.Revision < 0 {
		return ListenerCard{}, ErrInvalid
	}
	listeners := slices.Clone(c.Listeners)
	slices.Sort(listeners)
	listeners = slices.Compact(listeners)
	if len(listeners) > MaxProfiles || slices.ContainsFunc(listeners, func(id int64) bool { return id <= 0 }) {
		return ListenerCard{}, ErrInvalid
	}
	if listeners == nil {
		listeners = []int64{}
	}
	c.Listeners = listeners
	return c, nil
}
