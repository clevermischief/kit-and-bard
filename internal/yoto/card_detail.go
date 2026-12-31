package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

type CardTrack struct {
	Type     string `json:"type,omitempty"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	IconURL  string `json:"icon_url"`
	Duration *int64 `json:"duration"`
	Format   string `json:"format,omitempty"`
	// Label is the overlayLabel the player draws for this track; "" for none.
	Label string `json:"label,omitempty"`
	// WebIcon means the card names a web-address icon for this track. The
	// address stays on the server; the browser asks for it by card and keys.
	WebIcon bool `json:"web_icon,omitempty"`
}
type CardChapter struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	IconURL  string `json:"icon_url"`
	Duration *int64 `json:"duration"`
	WebIcon  bool   `json:"web_icon,omitempty"`
	// Label is the chapter's overlayLabel, else its single track's.
	Label  string      `json:"label,omitempty"`
	Tracks []CardTrack `json:"tracks"`
}
type CardAttribute struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type CardSelection struct {
	SecondsIn  *int   `json:"seconds_in,omitempty"`
	CardID     string `json:"card_id"`
	ChapterKey string `json:"chapter_key"`
	TrackKey   string `json:"track_key"`
	Revision   string `json:"detail_revision"`
}
type CardDetail struct {
	Card              LibraryCard     `json:"card"`
	Chapters          []CardChapter   `json:"chapters"`
	Metadata          []CardAttribute `json:"metadata"`
	ContentsAvailable bool            `json:"contents_available"`
	Revision          string          `json:"revision"`
	// Source is the upstream body exactly as read. It is saved server-side
	// and never serialised to the browser or the details cache.
	Source json.RawMessage `json:"-"`
}

type detailNode struct {
	Type     string `json:"type"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	Duration *int64 `json:"duration"`
	Format   string `json:"format"`
	// OverlayLabel is the text the player draws for the item.
	OverlayLabel string `json:"overlayLabel"`
	TrackURL     string `json:"trackUrl"`
	Display      struct {
		Icon    string `json:"icon16x16"`
		IconURL string `json:"iconUrl16x16"`
	} `json:"display"`
	Tracks []detailNode `json:"tracks"`
}

// CardDetail projects only browser-safe fields; Source keeps the whole body for
// the server. /card is the verified legacy fallback for official content.
func (a API) CardDetail(ctx context.Context, token, id string) (CardDetail, error) {
	if !ValidCardID(id) {
		return CardDetail{}, ErrInvalidCardID
	}
	var response struct {
		Card *struct {
			ID       string                     `json:"cardId"`
			Title    string                     `json:"title"`
			User     string                     `json:"userId"`
			Shares   json.RawMessage            `json:"shareCount"`
			Created  json.RawMessage            `json:"createdAt"`
			Updated  json.RawMessage            `json:"updatedAt"`
			Source   string                     `json:"sourceCardId"`
			Metadata map[string]json.RawMessage `json:"metadata"`
			Content  *struct {
				Chapters *[]detailNode              `json:"chapters"`
				Config   map[string]json.RawMessage `json:"config"`
			} `json:"content"`
		} `json:"card"`
	}
	source, err := a.cardSource(ctx, token, id, &response)
	if err != nil {
		return CardDetail{}, err
	}
	wire := response.Card
	if wire == nil || (wire.ID != "" && wire.ID != id) || !ValidCardTitle(strings.TrimSpace(wire.Title)) {
		return CardDetail{}, errors.New("invalid card details")
	}
	result := CardDetail{Source: source, Card: LibraryCard{ID: id, Title: strings.TrimSpace(wire.Title), Description: metadataText(wire.Metadata["description"], 16000)}, Chapters: []CardChapter{}, Metadata: detailAttributes(wire.Metadata)}
	result.Card.Kind = detailKind(wire.User)
	result.Card.ChangedAt = firstDate(wire.Updated)
	result.Card.Duration = detailMediaDuration(wire.Metadata["media"])
	result.Metadata = appendAttribute(result.Metadata, "created", dateText(wire.Created))
	result.Metadata = appendAttribute(result.Metadata, "shares", metadataText(wire.Shares, 128))
	if ValidCardID(wire.Source) {
		result.Metadata = appendAttribute(result.Metadata, "source_card", wire.Source)
	}
	if wire.Content != nil {
		for _, key := range []string{"onlineOnly", "shuffle"} {
			result.Metadata = appendAttribute(result.Metadata, key, metadataText(wire.Content.Config[key], 128))
		}
		if wire.Content.Chapters != nil {
			chapters, err := detailChapters(*wire.Content.Chapters)
			if err != nil {
				return CardDetail{}, err
			}
			result.Chapters, result.ContentsAvailable = chapters, true
		}
	}
	return result, nil
}

// cardSource reads /card/{id} once, keeping the exact body and decoding it into out.
func (a API) cardSource(ctx context.Context, token, id string, out any) (json.RawMessage, error) {
	var source json.RawMessage
	if err := a.getJSON(ctx, token, "/card/"+id, &source); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(source, out); err != nil {
		return nil, errors.New("invalid card details")
	}
	return source, nil
}

func detailChapters(nodes []detailNode) ([]CardChapter, error) {
	if len(nodes) > 1000 {
		return nil, errors.New("too many chapters")
	}
	out := make([]CardChapter, 0, len(nodes))
	total := 0
	for _, node := range nodes {
		total += len(node.Tracks)
		if total > 10000 {
			return nil, errors.New("too many tracks")
		}
		chapter := CardChapter{Key: safeDetailKey(node.Key), Title: libraryText(node.Title, 512), Duration: detailDuration(node.Duration), IconURL: detailIcon(node.Display.Icon), WebIcon: WebAddress(node.Display.IconURL) != "", Label: chapterLabel(node), Tracks: []CardTrack{}}
		for _, track := range node.Tracks {
			chapter.Tracks = append(chapter.Tracks, CardTrack{Type: detailTrackType(track.Type), Key: safeDetailKey(track.Key), Title: libraryText(track.Title, 512), Duration: detailDuration(track.Duration), IconURL: detailIcon(track.Display.Icon), Format: detailFormat(track.Format), WebIcon: WebAddress(track.Display.IconURL) != "", Label: PlayerLabel(track.OverlayLabel)})
		}
		chapter = finishChapter(chapter)
		out = append(out, chapter)
	}
	return readableChapterTitles(out), nil
}

func detailTrackType(value string) string {
	if value == "stream" {
		return "stream"
	}
	return ""
}

func detailFormat(value string) string {
	switch value {
	case "mp3", "aac", "opus", "ogg", "wav", "flac", "m4a":
		return value
	default:
		return ""
	}
}

func readableChapterTitles(chapters []CardChapter) []CardChapter {
	counts := make(map[string]int)
	for _, chapter := range chapters {
		counts[chapter.Title]++
	}
	for index, chapter := range chapters {
		if counts[chapter.Title] > 1 && len(chapter.Tracks) == 1 && chapter.Tracks[0].Title != "" {
			chapters[index].Title = chapter.Tracks[0].Title
		}
	}
	return chapters
}

func finishChapter(chapter CardChapter) CardChapter {
	if len(chapter.Tracks) == 1 && strings.Trim(chapter.Title, "0123456789 -\t") == "" {
		chapter.Title = chapter.Tracks[0].Title
	}
	var sum int64
	complete := len(chapter.Tracks) > 0
	for _, track := range chapter.Tracks {
		if track.Duration == nil {
			complete = false
		} else {
			sum += *track.Duration
		}
		if chapter.IconURL == "" && !chapter.WebIcon {
			chapter.IconURL, chapter.WebIcon = track.IconURL, track.WebIcon
		}
	}
	if chapter.Duration == nil && complete {
		chapter.Duration = &sum
	}
	return chapter
}

func safeDetailKey(value string) string {
	if len(value) > 128 || strings.ContainsFunc(value, unicode.IsControl) {
		return ""
	}
	return value
}
func detailDuration(value *int64) *int64 {
	if !validLibraryNumber(value, 31536000) {
		return nil
	}
	return value
}

// iconImageBase is where Yoto serves a "yoto:#" icon's image.
const iconImageBase = "https://media-secure-v2.api.yotoplay.com/icons/"

// IsIconImageURL reports whether an address is a card icon's image, which the artwork cache
// keeps for good.
func IsIconImageURL(raw string) bool { return strings.HasPrefix(raw, iconImageBase) }

// IconRefFromImageURL is the "yoto:#" reference of an icon image on Yoto, or "" for any
// other address.
func IconRefFromImageURL(raw string) string {
	id, ok := strings.CutPrefix(raw, iconImageBase)
	if !ok {
		return ""
	}
	return iconRef("yoto:#" + id)
}

func detailIcon(value string) string {
	if strings.HasPrefix(value, "yoto:#") {
		id := strings.TrimPrefix(value, "yoto:#")
		if len(id) < 8 || len(id) > 128 || strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-") != "" {
			return ""
		}
		return iconImageBase + id
	}
	return SafeLibraryArtworkURL(value)
}
