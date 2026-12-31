package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// OwnCard is one of the account's own MYO cards as GET /content/mine lists it.
type OwnCard struct {
	ID        string
	Title     string
	CoverURL  string    // a safe artwork address, or ""
	UpdatedAt time.Time // zero when Yoto gave none
}

// OwnTrack is one track of an own card, in card order, as GET /content/{id} returns it.
// Icon is the "yoto:#" reference a card body carries; IconURL is where its image is.
type OwnTrack struct {
	Chapter      int // 0-based chapter position
	ChapterKey   string
	ChapterTitle string
	Label        string // the chapter's overlayLabel
	TrackKey     string
	Title        string
	Type         string // "audio" or "stream"
	Format       string
	Channels     string
	TrackURL     string // "yoto:#<sha256>" for uploads, the address for streams
	Duration     float64
	FileSize     int64
	Icon         string
	IconURL      string
	WebIcon      string // the web icon's address (iconUrl16x16), the track's else the chapter's
}

// OwnCardBody is an own card's title and tracks, in order, with the body exactly as read.
// Podcast is true for a card that follows a podcast feed, which the builder never edits.
type OwnCardBody struct {
	CoverURL    string
	ID          string
	Title       string
	UpdatedAt   time.Time // zero when Yoto gave none
	Description string
	Podcast     bool
	Tracks      []OwnTrack
	Source      json.RawMessage
}

// maxOwnCards bounds the list; a household with more is refused rather than cut short.
const maxOwnCards = 5000

// OwnCards lists the account's own MYO cards with the Studio grant's content scopes.
// Cards shared with the account are not listed.
func (a API) OwnCards(ctx context.Context, token string) ([]OwnCard, error) {
	var response struct {
		Cards *[]struct {
			ID       string `json:"cardId"`
			Title    string `json:"title"`
			Updated  string `json:"updatedAt"`
			Metadata struct {
				Cover struct {
					Large string `json:"imageL"`
				} `json:"cover"`
			} `json:"metadata"`
		} `json:"cards"`
	}
	if err := a.getJSON(ctx, token, "/content/mine", &response); err != nil {
		return nil, err
	}
	if response.Cards == nil || len(*response.Cards) > maxOwnCards {
		return nil, errors.New("invalid own content list")
	}
	cards := make([]OwnCard, 0, len(*response.Cards))
	for _, c := range *response.Cards {
		if !ValidCardID(c.ID) {
			return nil, errors.New("invalid own content list")
		}
		updated, _ := time.Parse(time.RFC3339, c.Updated)
		cards = append(cards, OwnCard{ID: c.ID, Title: strings.TrimSpace(c.Title), CoverURL: SafeLibraryArtworkURL(c.Metadata.Cover.Large), UpdatedAt: updated})
	}
	return cards, nil
}

type ownDisplay struct {
	Icon    string `json:"icon16x16"`
	IconURL string `json:"iconUrl16x16"`
}

type ownTrack struct {
	Key          string     `json:"key"`
	Title        string     `json:"title"`
	OverlayLabel string     `json:"overlayLabel"`
	Type         string     `json:"type"`
	Format       string     `json:"format"`
	Channels     string     `json:"channels"`
	TrackURL     string     `json:"trackUrl"`
	Duration     float64    `json:"duration"`
	FileSize     float64    `json:"fileSize"`
	Display      ownDisplay `json:"display"`
}

type ownChapter struct {
	Key          string     `json:"key"`
	Title        string     `json:"title"`
	OverlayLabel string     `json:"overlayLabel"`
	Display      ownDisplay `json:"display"`
	Tracks       []ownTrack `json:"tracks"`
}

// OwnCardContent reads one own card in full. Only the fields the Studio library needs
// are projected; Source keeps the whole body for the server, so an edit can keep every
// field it does not change.
func (a API) OwnCardContent(ctx context.Context, token, id string) (OwnCardBody, error) {
	if !ValidCardID(id) {
		return OwnCardBody{}, ErrInvalidCardID
	}
	var source json.RawMessage
	if err := a.getJSON(ctx, token, "/content/"+id, &source); err != nil {
		return OwnCardBody{}, err
	}
	var response struct {
		Card *struct {
			ID       string `json:"cardId"`
			Title    string `json:"title"`
			Updated  string `json:"updatedAt"`
			Metadata struct {
				Cover       CardCover `json:"cover"`
				Description string    `json:"description"`
				Category    string    `json:"category"`
				FeedURL     string    `json:"feedUrl"`
			} `json:"metadata"`
			Content struct {
				Chapters     []ownChapter `json:"chapters"`
				EditSettings struct {
					PodcastType string `json:"podcastType"`
				} `json:"editSettings"`
			} `json:"content"`
		} `json:"card"`
	}
	if err := json.Unmarshal(source, &response); err != nil || response.Card == nil || (response.Card.ID != "" && response.Card.ID != id) {
		return OwnCardBody{}, errors.New("invalid own card")
	}
	c := response.Card
	updated, _ := time.Parse(time.RFC3339, c.Updated)
	body := OwnCardBody{ID: id, CoverURL: SafeLibraryArtworkURL(c.Metadata.Cover.ImageL), Title: strings.TrimSpace(c.Title), UpdatedAt: updated, Description: strings.TrimSpace(c.Metadata.Description), Source: source,
		Podcast: c.Metadata.Category == "podcast" || c.Metadata.FeedURL != "" || c.Content.EditSettings.PodcastType != ""}
	for n, ch := range c.Content.Chapters {
		for _, t := range ch.Tracks {
			icon, web := t.Display.Icon, t.Display.IconURL
			if icon == "" {
				icon = ch.Display.Icon // the Yoto app shows the chapter's icon on a track without one
			}
			if web == "" {
				web = ch.Display.IconURL
			}
			body.Tracks = append(body.Tracks, OwnTrack{Chapter: n, ChapterKey: ch.Key, ChapterTitle: strings.TrimSpace(ch.Title),
				Label: strings.TrimSpace(ch.OverlayLabel), TrackKey: t.Key, Title: strings.TrimSpace(t.Title), Type: t.Type, Format: t.Format,
				Channels: t.Channels, TrackURL: t.TrackURL, Duration: t.Duration, FileSize: int64(t.FileSize), Icon: iconRef(icon), IconURL: detailIcon(icon),
				WebIcon: webIcon(web)})
		}
	}
	return body, nil
}

// IconImageURL is where the image of a "yoto:#" icon reference is, as the Inspector loads
// it, or "" for anything else.
func IconImageURL(ref string) string {
	if iconRef(ref) == "" {
		return ""
	}
	return detailIcon(ref)
}

// webIcon keeps a web icon's address exactly as the card has it, so an edit that leaves it
// alone writes it back unchanged, or "" when it is not a web address.
func webIcon(raw string) string {
	if WebAddress(raw) == "" || raw != strings.TrimSpace(raw) {
		return ""
	}
	return raw
}

// iconRef keeps a "yoto:#" icon reference a card body may carry again, or "".
func iconRef(value string) string {
	if strings.HasPrefix(value, "yoto:#") && detailIcon(value) != "" {
		return value
	}
	return ""
}

// PlayableTracks reads an own card with ?playable=true, which turns each uploaded track's
// reference into a signed address the parent's browser can play. The addresses last
// days but are used at once and never kept or logged; they are keyed by chapter and track.
func (a API) PlayableTracks(ctx context.Context, token, id string) (map[[2]string]string, error) {
	if !ValidCardID(id) {
		return nil, ErrInvalidCardID
	}
	var response struct {
		Card *struct {
			Content struct {
				Chapters []ownChapter `json:"chapters"`
			} `json:"content"`
		} `json:"card"`
	}
	if err := a.getJSON(ctx, token, "/content/"+id+"?playable=true", &response); err != nil {
		return nil, err
	}
	if response.Card == nil {
		return nil, errors.New("invalid own card")
	}
	urls := map[[2]string]string{}
	for _, ch := range response.Card.Content.Chapters {
		for _, t := range ch.Tracks {
			if strings.HasPrefix(t.TrackURL, "https://") {
				urls[[2]string{ch.Key, t.Key}] = t.TrackURL
			}
		}
	}
	return urls, nil
}
