// Package relationships projects household editions and series without merging cards.
package relationships

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"kitandbard/internal/yoto"
)

var (
	ErrInvalid  = errors.New("invalid card relationship")
	ErrConflict = errors.New("card relationships changed")
	ErrMissing  = errors.New("card not in library")
)

type SeriesSetting struct {
	Mode     string `json:"mode"`
	Title    string `json:"title"`
	Position *int64 `json:"position"`
}

type RelatedCard struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
	Position *int64 `json:"position"`
}

// Record contains only local current-library evidence.
type Record struct {
	Card                                                        RelatedCard
	Author, ProviderSeries, ProviderPosition, SourceID, WorkKey string
	Setting                                                     SeriesSetting
}

type RelationshipView struct {
	CardID      string        `json:"card_id"`
	Revision    int64         `json:"revision"`
	Setting     SeriesSetting `json:"setting"`
	SeriesTitle string        `json:"series_title"`
	Position    *int64        `json:"position"`
	Versions    []RelatedCard `json:"versions"`
	Suggestions []RelatedCard `json:"suggestions"`
	Series      []RelatedCard `json:"series"`
	Previous    []RelatedCard `json:"previous"`
	Next        []RelatedCard `json:"next"`
}

type RelationshipChange struct {
	CardID   string        `json:"card_id"`
	Revision int64         `json:"revision"`
	Action   string        `json:"action"`
	TargetID string        `json:"target_id"`
	Setting  SeriesSetting `json:"setting"`
}

func ValidChange(c RelationshipChange) bool {
	if !yoto.ValidCardID(c.CardID) || c.Revision < 0 {
		return false
	}
	switch c.Action {
	case "link":
		return yoto.ValidCardID(c.TargetID) && c.CardID != c.TargetID && emptySetting(c.Setting)
	case "unlink":
		return c.TargetID == "" && emptySetting(c.Setting)
	case "series":
		return c.TargetID == "" && validSetting(c.Setting)
	default:
		return false
	}
}

func emptySetting(s SeriesSetting) bool { return s.Mode == "" && s.Title == "" && s.Position == nil }

func validSetting(s SeriesSetting) bool {
	if s.Mode == "provider" || s.Mode == "none" {
		return s.Title == "" && s.Position == nil
	}
	return s.Mode == "local" && strings.TrimSpace(s.Title) != "" && len(s.Title) <= 512 && utf8.ValidString(s.Title) &&
		!strings.ContainsFunc(s.Title, unicode.IsControl) && (s.Position == nil || *s.Position >= 1 && *s.Position <= 10000)
}

func Key(s string) string {
	return strings.Join(strings.Fields(cases.Fold().String(norm.NFKC.String(s))), " ")
}
