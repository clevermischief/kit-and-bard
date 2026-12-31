package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
)

// LibraryCard is household metadata only: never audio, owners or sharing URLs.
type LibraryCard struct {
	FamilyEntryCreatedAt *int64 `json:"-"` // Extra evidence from the family listing, used only while syncing.

	ShelfPosition   int    `json:"shelf_position,omitempty"`
	PhotoURL        string `json:"photo_url,omitempty"`
	DigitalCoverURL string `json:"digital_cover_url,omitempty"`
	ID              string `json:"id"`
	Title           string `json:"title"`
	CoverURL        string `json:"cover_url"`
	Author          string `json:"author"`
	Series          string `json:"series"`
	Description     string `json:"description"`
	Kind            string `json:"kind"`
	Duration        *int64 `json:"duration"`
	AddedAt         *int64 `json:"added_at"`
	ChangedAt       *int64 `json:"changed_at"`
	PlayedAt        *int64 `json:"played_at"`
}

type coverImages struct {
	Large  string `json:"imageL"`
	Medium string `json:"imageM"`
	Small  string `json:"imageS"`
}

func (c coverImages) displayURL(useDefault bool) string {
	for _, raw := range []string{c.Large, c.Medium, c.Small} {
		if safe := SafeLibraryArtworkURL(raw); safe != "" {
			return safe
		}
	}
	if useDefault {
		return NoCoverURL
	}
	return ""
}

type libraryItem struct {
	ID        string          `json:"cardId"`
	Added     json.RawMessage `json:"addedAt"`
	Created   json.RawMessage `json:"createdAt"`
	Updated   json.RawMessage `json:"updatedAt"`
	Played    json.RawMessage `json:"lastPlayedAt"`
	ShareType string          `json:"shareType"`
	Reason    string          `json:"reason"`
	Card      struct {
		ID       string          `json:"cardId"`
		Title    string          `json:"title"`
		User     string          `json:"userId"`
		Updated  json.RawMessage `json:"updatedAt"`
		Metadata struct {
			Author      string      `json:"author"`
			Authors     []string    `json:"authors"`
			Series      string      `json:"seriestitle"`
			Description string      `json:"description"`
			Cover       coverImages `json:"cover"`
			Media       struct {
				Duration *int64 `json:"duration"`
			} `json:"media"`
		} `json:"metadata"`
	} `json:"card"`
}

// Library uses the verified legacy family-library shape, without N+1 card reads.
func (a API) Library(ctx context.Context, token string) ([]LibraryCard, error) {
	var response struct {
		Cards *[]libraryItem `json:"cards"`
	}
	if err := a.getJSON(ctx, token, "/card/family/library", &response); err != nil {
		return nil, err
	}
	if response.Cards == nil || len(*response.Cards) > 10000 {
		return nil, errors.New("invalid library response")
	}
	cards := make([]LibraryCard, 0, len(*response.Cards))
	seen := make(map[string]bool)
	for _, item := range *response.Cards {
		card := projectLibraryCard(item)
		if !ValidLibraryCard(card) || seen[card.ID] {
			return nil, errors.New("invalid library metadata")
		}
		seen[card.ID] = true
		cards = append(cards, card)
	}
	return cards, nil
}

func projectLibraryCard(item libraryItem) LibraryCard {
	m := item.Card.Metadata
	id := item.ID
	if id == "" {
		id = item.Card.ID
	}
	if item.Card.ID != "" && item.Card.ID != id {
		id = ""
	}
	kind := "other"
	if item.Card.User == "yoto" {
		kind = "official"
	} else if item.ShareType == "myo" || item.Reason == "myo-content-add" {
		kind = "myo"
	}
	cover := m.Cover.displayURL(kind == "myo")
	author := m.Author
	if author == "" {
		author = strings.Join(m.Authors, ", ")
	}
	duration := m.Media.Duration
	if duration != nil && (*duration < 0 || *duration > 31536000) {
		duration = nil
	}
	return LibraryCard{ID: id, Title: strings.TrimSpace(item.Card.Title), CoverURL: cover,
		Author: libraryText(author, 2048), Series: libraryText(m.Series, 1024), Description: libraryText(m.Description, 16000),
		Kind: kind, Duration: duration, FamilyEntryCreatedAt: firstDate(item.Created), AddedAt: firstDate(item.Added, item.Created),
		ChangedAt: firstDate(item.Card.Updated, item.Updated), PlayedAt: firstDate(item.Played)}
}

func libraryText(value string, limit int) string {
	if len(value) > limit {
		return ""
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, value))
}

// Provider dates are not first-seen dates. Invalid/absent dates remain unknown.
func firstDate(values ...json.RawMessage) *int64 {
	for _, raw := range values {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			continue
		}
		date, err := time.Parse(time.RFC3339Nano, value)
		if err == nil && date.UnixMilli() > 0 && date.Year() <= 9999 {
			ms := date.UnixMilli()
			return &ms
		}
	}
	return nil
}

func ValidLibraryCard(card LibraryCard) bool {
	return ValidCardID(card.ID) && ValidCardTitle(card.Title) && len(card.Author) <= 2048 &&
		len(card.Series) <= 1024 && len(card.Description) <= 16000 &&
		(card.CoverURL == "" || SafeLibraryArtworkURL(card.CoverURL) == card.CoverURL) &&
		(card.Kind == "official" || card.Kind == "myo" || card.Kind == "other") &&
		validLibraryNumber(card.Duration, 31536000) && validLibraryNumber(card.AddedAt, 253402300799999) &&
		validLibraryNumber(card.FamilyEntryCreatedAt, 253402300799999) && validLibraryNumber(card.ChangedAt, 253402300799999) &&
		validLibraryNumber(card.PlayedAt, 253402300799999)
}

func validLibraryNumber(value *int64, maximum int64) bool {
	return value == nil || (*value >= 0 && *value <= maximum)
}
