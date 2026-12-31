package instanceexport

import "encoding/json"

// ListenerRecord is one listener profile: the name the household gave, an optional
// colour, its visible players and its favourite cards. No age, birth date or photo exists.
type ListenerRecord struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Colour     string   `json:"colour"`
	Players    []string `json:"players"`
	Favourites []string `json:"favourites"`
}

// CardRatingRecord is the household's one star rating for a card (1-5).
type CardRatingRecord struct {
	CardID string `json:"card_id"`
	Stars  int    `json:"stars"`
}

// KeyRecord is one API key, a jukebox among them: its name and scope.
// Its secret is never exported, so an imported key needs a new one; its use times and
// addresses stay behind.
type KeyRecord struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	AllPlayers  bool              `json:"all_players"`
	Players     []string          `json:"players"`
	AllCards    bool              `json:"all_cards"`
	Cards       []string          `json:"cards"`
	Permissions []string          `json:"permissions"`
	Schedule    []json.RawMessage `json:"schedule"`
	Paused      bool              `json:"paused"`
	Origins     []string          `json:"origins"`
	Preset      string            `json:"preset"`
	ExpiresAt   int64             `json:"expires_at"`
}
