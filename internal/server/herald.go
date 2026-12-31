package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/apikey"
)

// HeraldKey is what a key may know about itself: its scope, permissions and whether its
// hours are open now. Closed is "paused", "schedule" or "".
type HeraldKey struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Preset      string   `json:"preset"`
	Permissions []string `json:"permissions"`
	AllPlayers  bool     `json:"all_players"`
	Players     []string `json:"players"`
	AllCards    bool     `json:"all_cards"`
	Open        bool     `json:"open"`
	Closed      string   `json:"closed"`
	ExpiresAt   int64    `json:"expires_at"`
}

// HeraldPlayers is the key's players and whether the household's players are reachable.
type HeraldPlayers struct {
	Status  string         `json:"status"`
	Players []HeraldPlayer `json:"players"`
}

// HeraldCards is the key's cards, in library order, with their covers by art pass.
type HeraldCards struct {
	Cards []HeraldCard `json:"cards"`
}

// HeraldPeople is the listener profiles the key may show.
type HeraldPeople struct {
	People []HeraldPerson `json:"people"`
}

func (a *accountHandlers) heraldKeyRoute(w http.ResponseWriter, _ *http.Request, j apikey.Key) {
	state := a.jukeboxState(j, nil)
	replyJSON(w, http.StatusOK, HeraldKey{ID: j.ID, Name: j.Name, Preset: j.Preset, Permissions: j.Permissions, AllPlayers: j.AllPlayers,
		Players: j.Players, AllCards: j.AllCards, Open: state.Open, Closed: state.Closed, ExpiresAt: j.ExpiresAt})
}

func (a *accountHandlers) heraldPlayersRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	status, players := a.heraldPlayers(r.Context(), j)
	replyJSON(w, http.StatusOK, HeraldPlayers{Status: status, Players: players})
}

func (a *accountHandlers) heraldPlayerRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	_, players := a.heraldPlayers(r.Context(), j)
	for _, p := range players {
		if p.ID == r.PathValue("id") {
			replyJSON(w, http.StatusOK, p)
			return
		}
	}
	apiError(w, http.StatusNotFound, "player_not_allowed")
}

// heraldPlayers is the key's players, with a cover only for a card the key may see.
func (a *accountHandlers) heraldPlayers(ctx context.Context, j apikey.Key) (string, []HeraldPlayer) {
	covers := map[string]string{}
	if j.Allows(apikey.PermCardsRead) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if cards, err := a.keyCards(ctx, j); err == nil {
			for _, card := range cards {
				covers[card.ID] = keyCover(card.CoverURL, j.ArtPass())
			}
		}
	}
	return a.keyPlayers(j, covers)
}

func (a *accountHandlers) heraldCardsRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cards, err := a.keyCards(ctx, j)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	_, out := a.keyBrowsing(ctx, j, a.jukeboxState(j, cards).Cards)
	if !j.Allows(apikey.PermPeopleRead) { // which child likes a card is a profile detail
		for i := range out {
			out[i].People = []int64{}
		}
	}
	replyJSON(w, http.StatusOK, HeraldCards{Cards: out})
}

func (a *accountHandlers) heraldPeopleRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	people, _ := a.keyBrowsing(ctx, j, nil)
	replyJSON(w, http.StatusOK, HeraldPeople{People: people})
}
