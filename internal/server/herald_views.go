package server

import (
	"context"
	"kitandbard/internal/library"
	"net/http"
	"slices"
	"strings"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/artwork"
	"kitandbard/internal/daynight"
	"kitandbard/internal/listeners"
	"kitandbard/internal/yoto"
)

// HeraldPlayer is what a key may see of a player: no settings, no history. The control
// facts carry the dashboard's own names, so the jukebox page enables each button by the same
// rules as the player page. CanControl is CanControlPlayback, kept for API clients.
type HeraldPlayer struct {
	ID                 string             `json:"id"`
	Name               string             `json:"name"`
	Model              string             `json:"model"`
	ShellColour        string             `json:"shell_colour"`
	Online             bool               `json:"online"`
	Connection         string             `json:"connection"`
	Commandable        bool               `json:"commandable"`
	CanControl         bool               `json:"can_control"`
	CanControlPlayback bool               `json:"can_control_playback"`
	CanStartCard       bool               `json:"can_start_card"`
	CardPresence       string             `json:"card_presence"`
	Playback           string             `json:"playback"`
	CardID             string             `json:"card_id"`
	CardTitle          string             `json:"card_title"`
	Cover              string             `json:"cover"`
	ChapterKey         string             `json:"chapter_key"`
	ChapterTitle       string             `json:"chapter_title"`
	TrackKey           string             `json:"track_key"`
	TrackTitle         string             `json:"track_title"`
	Position           *int64             `json:"position"`
	Duration           *int64             `json:"duration"`
	PositionObservedAt int64              `json:"position_observed_at"`
	Volume             *int64             `json:"volume"`
	VolumeMax          *int64             `json:"volume_max"`
	DayMode            *bool              `json:"day_mode"`
	DayNight           *daynight.Schedule `json:"day_night"`
	Battery            *int64             `json:"battery"`
	Charging           *bool              `json:"charging"`
}

// HeraldCard is one card a key may play, with what its sorts and Pick for me read, as
// in the Library: dates, series, the household favourite and stars, and which of the
// key's people have it as a favourite.
type HeraldCard struct {
	ShelfPosition int     `json:"shelf_position,omitempty"`
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Cover         string  `json:"cover"`
	Series        string  `json:"series"`
	AddedAt       *int64  `json:"added_at"`
	PlayedAt      *int64  `json:"played_at"`
	Favourite     bool    `json:"favourite"`
	Stars         int     `json:"stars"`
	People        []int64 `json:"people"`
}

// HeraldPerson is a listener profile the key shows, with only the key's players.
type HeraldPerson struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Colour  string   `json:"colour"`
	Players []string `json:"players"`
}

// JukeboxState is everything a jukebox screen draws. Closed says why commands are refused:
// "paused", "schedule" or "" when open. Theme is the look the page opens in.
type JukeboxState struct {
	Name     string         `json:"name"`
	Controls []string       `json:"controls"`
	Open     bool           `json:"open"`
	Closed   string         `json:"closed"`
	Status   string         `json:"status"`
	Theme    string         `json:"theme"`
	Players  []HeraldPlayer `json:"players"`
	People   []HeraldPerson `json:"people"`
	Cards    []HeraldCard   `json:"cards"`
	Revision int64          `json:"revision"`
}

func (a *accountHandlers) jukeboxStateRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cards, err := a.keyCards(ctx, j)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	state := a.jukeboxState(j, cards)
	state.People, state.Cards = a.keyBrowsing(ctx, j, state.Cards)
	replyJSON(w, http.StatusOK, state)
}

func (a *accountHandlers) jukeboxState(j apikey.Key, cards []yoto.LibraryCard) JukeboxState {
	state := JukeboxState{Name: j.Name, Controls: keyControls(j), Revision: j.Revision, Theme: j.Theme, Players: []HeraldPlayer{}, People: []HeraldPerson{},
		Cards: make([]HeraldCard, 0, len(cards))}
	if state.Theme == "" {
		state.Theme = "system"
	}
	state.Open = j.Open(a.opts.Now(), a.householdLocation())
	if !state.Open {
		state.Closed = "schedule"
		if j.Paused {
			state.Closed = "paused"
		}
	}
	positions := library.ShelfPositions(cards)
	covers := map[string]string{}
	for _, card := range cards {
		cover := keyCover(card.CoverURL, j.ArtPass())
		covers[card.ID] = cover
		state.Cards = append(state.Cards, HeraldCard{ShelfPosition: positions[card.ID], ID: card.ID, Title: card.Title, Cover: cover, Series: card.Series, AddedAt: card.AddedAt,
			PlayedAt: card.PlayedAt, People: []int64{}})
	}
	state.Status, state.Players = a.keyPlayers(j, covers)
	return state
}

func (a *accountHandlers) keyPlayers(j apikey.Key, covers map[string]string) (string, []HeraldPlayer) {
	players := []HeraldPlayer{}
	if a.opts.Players == nil {
		return "unavailable", players
	}
	fleet := a.opts.Players.Current()
	for _, p := range fleet.Players {
		if !j.HasPlayer(p.ID) {
			continue
		}
		if a.giftHidden(p.ActiveCardID) {
			p.Position, p.Duration = nil, nil
			p.ActiveCardID, p.ActiveChapterKey, p.ActiveTrackKey = "", "", ""
			p.CardTitle, p.ChapterTitle, p.TrackTitle = "", "", ""
		}
		online := p.Connection == "online"
		players = append(players, HeraldPlayer{ID: p.ID, Name: p.Name, Model: p.Model, ShellColour: p.ShellColour, Online: online, Connection: p.Connection,
			Commandable: online && len(p.ControlRevision) == 64, CanControl: online && p.PlaybackControllable, CanControlPlayback: online && p.PlaybackControllable,
			CanStartCard: online && p.CardStartControllable, CardPresence: p.CardPresence, Playback: p.Playback, CardID: p.ActiveCardID, CardTitle: p.CardTitle,
			Cover: covers[p.ActiveCardID], ChapterKey: p.ActiveChapterKey, ChapterTitle: p.ChapterTitle, TrackKey: p.ActiveTrackKey, TrackTitle: p.TrackTitle,
			Position: p.Position, Duration: p.Duration, PositionObservedAt: p.PositionObservedAt, Volume: p.VolumeStep, VolumeMax: p.VolumeMax,
			DayMode: p.DayMode, DayNight: p.DayNight, Battery: p.Battery, Charging: p.Charging})
	}
	return fleet.Status, players
}

// keyBrowsing adds the people the key shows and each card's favourites and stars,
// from the same annotations and profiles the Library reads. Without them the key still
// works: everything is then a plain random pick.
func (a *accountHandlers) keyBrowsing(ctx context.Context, j apikey.Key, cards []HeraldCard) ([]HeraldPerson, []HeraldCard) {
	people := []HeraldPerson{}
	if a.opts.Listeners != nil {
		if overview, err := a.opts.Listeners.Overview(ctx); err == nil {
			people = keyPeople(j, overview, cards)
		}
	}
	if source, ok := a.opts.Library.(annotationSource); ok {
		if annotations, err := source.Annotations(ctx); err == nil {
			pinned := map[string]bool{}
			for _, card := range annotations.Cards {
				pinned[card.CardID] = card.Pinned
			}
			for i := range cards {
				cards[i].Favourite = pinned[cards[i].ID]
			}
		}
	}
	return people, cards
}

// keyPeople is the profiles the key shows, with only its players, and it fills each
// card's stars and its favourites among those people.
func keyPeople(j apikey.Key, overview listeners.Overview, cards []HeraldCard) []HeraldPerson {
	people := []HeraldPerson{}
	shown := map[int64]bool{}
	for _, l := range overview.Listeners {
		if !j.ShowsPerson(l.ID) {
			continue
		}
		players := slices.DeleteFunc(slices.Clone(l.Players), func(id string) bool { return !j.HasPlayer(id) })
		people = append(people, HeraldPerson{ID: l.ID, Name: l.Name, Colour: l.Colour, Players: players})
		shown[l.ID] = true
	}
	byCard := map[string]int{}
	for i, card := range cards {
		byCard[card.ID] = i
	}
	for _, saved := range overview.Cards {
		if i, ok := byCard[saved.CardID]; ok {
			cards[i].Stars = saved.Stars
			cards[i].People = slices.DeleteFunc(slices.Clone(saved.Listeners), func(id int64) bool { return !shown[id] })
		}
	}
	return people
}

// keyCover turns a cover's dashboard tile address into the key's own, so a key
// never contacts Yoto and never needs a dashboard session. The address carries the
// key's art pass instead of the secret, so it works in a plain <img>.
func keyCover(local, pass string) string {
	if key, ok := strings.CutPrefix(local, photoPrefix); ok && validPhotoKey(key) {
		return heraldPrefix + "art/" + pass + "/photo-" + key
	}
	key, ok := strings.CutPrefix(local, "/api/v1/artwork/")
	key, tile := strings.CutSuffix(key, "/"+artwork.TileVariant)
	if !ok || !tile || key == "" || strings.Contains(key, "/") {
		return ""
	}
	return heraldPrefix + "art/" + pass + "/" + key
}

// keyControls is the player controls the key holds, the part of its permissions the
// jukebox page shows as buttons.
func keyControls(j apikey.Key) []string {
	out := []string{}
	for _, control := range apikey.AllControls() {
		if j.Allows(control) {
			out = append(out, control)
		}
	}
	return out
}
