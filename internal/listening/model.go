package listening

import (
	"errors"
	"slices"
)

// Retention of daily totals and finished cards, in days.
const (
	DefaultTotalsDays = 1095
	MaxTotalsDays     = 3650
)

var (
	ErrInvalid  = errors.New("invalid listening request")
	ErrConfirm  = errors.New("shorter totals retention requires confirmation")
	ErrConflict = errors.New("listening settings changed")
)

// Kinds of period in In review.
const (
	KindWeek  = "week"
	KindMonth = "month"
	KindYear  = "year"
)

// reviewCards are the pictures a review can show, by the names the page uses.
func reviewCards() []string {
	return []string{"summary", "countdown", "top_card", "top_five", "top_day", "days", "records", "calendar", "finished",
		"how_far", "when", "repeat", "versus", "first_plays", "players"}
}

// ListeningSettings is the household's choice: how long totals are kept, and the cards each
// kind of review shows, in order. An empty list means the usual cards.
type ListeningSettings struct {
	TotalsDays int      `json:"totals_days"`
	Week       []string `json:"week"`
	Month      []string `json:"month"`
	Year       []string `json:"year"`
}

// ListeningSettingsView adds what the page needs to check a change before saving it.
type ListeningSettingsView struct {
	Settings    ListeningSettings `json:"settings"`
	HistoryDays int               `json:"history_days"`
	DefaultDays int               `json:"default_days"`
}

// ListeningSettingsChange replaces one part: TotalsDays when above 0, or the cards of Kind.
type ListeningSettingsChange struct {
	TotalsDays        int      `json:"totals_days"`
	ExpectedDays      int      `json:"expected_days"`
	ConfirmShortening bool     `json:"confirm_shortening"`
	Kind              string   `json:"kind"`
	Cards             []string `json:"cards"`
}

func validCards(cards []string) bool {
	for i, card := range cards {
		if !slices.Contains(reviewCards(), card) || slices.Contains(cards[:i], card) {
			return false
		}
	}
	return true
}

// Query asks for one period, both days included, for everyone, one player or one listener.
type Query struct {
	First, Last string
	Kind        string
	Player      string
	Listener    int64
}

// ListeningDay is one household day. CardID is its most-played card.
type ListeningDay struct {
	Day          string `json:"day"`
	Milliseconds int64  `json:"milliseconds"`
	Cards        int    `json:"cards"`
	CardID       string `json:"card_id"`
}

// ListeningSpan is a week, a month or an earlier period with its figures.
type ListeningSpan struct {
	First        string `json:"first"`
	Last         string `json:"last"`
	Milliseconds int64  `json:"milliseconds"`
	Cards        int    `json:"cards"`
	Sessions     int64  `json:"sessions"`
	Finished     int    `json:"finished"`
}

// ListeningCard is a card played in the period. Reached and Chapters are for a card not
// finished in it. A card the gift embargo hides has no ID and no title.
type ListeningCard struct {
	CardID       string `json:"card_id"`
	Title        string `json:"title"`
	Milliseconds int64  `json:"milliseconds"`
	Days         int    `json:"days"`
	Finishes     int    `json:"finishes"`
	Reached      int    `json:"reached"`
	Chapters     int    `json:"chapters"`
	FirstPlay    bool   `json:"first_play"`
	WeeksRunning int    `json:"weeks_running"`
	Hidden       bool   `json:"hidden"`
}

// ListeningChapter is a chapter with how often it was played.
type ListeningChapter struct {
	CardID string `json:"card_id"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	Plays  int    `json:"plays"`
}

// ListeningPlayer is one player's share of the period.
type ListeningPlayer struct {
	PlayerID     string `json:"player_id"`
	Name         string `json:"name"`
	Milliseconds int64  `json:"milliseconds"`
	CardID       string `json:"card_id"`
}

// ListeningReport is every figure of Stats and In review for one period.
type ListeningReport struct {
	Timezone     string `json:"timezone"`
	Today        string `json:"today"`
	First        string `json:"first"`
	Last         string `json:"last"`
	Running      bool   `json:"running"`
	TrackedFrom  string `json:"tracked_from"` // first day with totals, "" when there are none
	Milliseconds int64  `json:"milliseconds"`
	DaysCounted  int    `json:"days_counted"`
	DaysListened int    `json:"days_listened"`
	AverageMs    int64  `json:"average_ms"`
	DaysInARow   int    `json:"days_in_a_row"`
	RowRunning   bool   `json:"row_running"` // the run reaches today or yesterday
	Chapters     int64  `json:"chapters"`
	Cards        int    `json:"cards"`
	Sessions     int64  `json:"sessions"`
	Finished     int    `json:"finished"`
	// FirstPlays means earlier listening is known, so a first play says something.
	FirstPlays bool `json:"first_plays"`
	// RowsCovered means History still holds the period: Repeats and Reached are complete.
	RowsCovered bool               `json:"rows_covered"`
	Days        []ListeningDay     `json:"days"`
	TopDay      *ListeningDay      `json:"top_day"`
	TopWeek     *ListeningSpan     `json:"top_week"`
	TopMonth    *ListeningSpan     `json:"top_month"`
	Previous    *ListeningSpan     `json:"previous"`
	Played      []ListeningCard    `json:"played"`
	Hours       []int64            `json:"hours"`
	Players     []ListeningPlayer  `json:"players"`
	Repeats     []ListeningChapter `json:"repeats"`
	// Calendar is the twelve months to today, days with listening only.
	Calendar []ListeningDay `json:"calendar"`
}
