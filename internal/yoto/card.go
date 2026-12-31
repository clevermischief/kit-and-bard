package yoto

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CardTitleInfo excludes audio URLs, owners and raw upstream metadata.
type CardTitleInfo struct {
	Title, UpdatedAt string
	Presentation     *CardPresentation
}

// ValidCardID accepts the same bounded opaque IDs as card/start. It cannot
// introduce path separators, queries, fragments or arbitrary upstream URLs.
func ValidCardID(id string) bool { return cardIDPattern.MatchString(id) }

// CardTitle uses the verified legacy /card/{id} response shape. This endpoint
// remains undocumented; its failure must not interrupt player projection.
func (a API) CardTitle(ctx context.Context, accessToken, id string) (CardTitleInfo, error) {
	if !ValidCardID(id) {
		return CardTitleInfo{}, ErrInvalidCardID
	}
	var response struct {
		Card *struct {
			ID        string `json:"cardId"`
			Title     string `json:"title"`
			UpdatedAt string `json:"updatedAt"`
			User      string `json:"userId"` // "yoto" on official cards; read only to tell them apart
			Metadata  struct {
				Cover coverImages `json:"cover"`
			} `json:"metadata"`
			Content struct {
				Chapters []detailNode `json:"chapters"`
			} `json:"content"`
		} `json:"card"`
	}
	if err := a.getJSON(ctx, accessToken, "/card/"+id, &response); err != nil {
		return CardTitleInfo{}, err
	}
	if response.Card == nil {
		return CardTitleInfo{}, errors.New("card metadata unavailable")
	}
	card := response.Card
	title := strings.TrimSpace(card.Title)
	if (card.ID != "" && card.ID != id) || !ValidCardTitle(title) || !ValidCardVersion(card.UpdatedAt) {
		return CardTitleInfo{}, errors.New("invalid card metadata")
	}
	cover := card.Metadata.Cover
	presentation := &CardPresentation{CoverURL: cover.displayURL(card.User != "yoto" && cover == (coverImages{}))}
	if len(card.Content.Chapters) <= 1000 {
		for _, chapter := range card.Content.Chapters {
			if len(chapter.Key) > 512 {
				presentation.ChapterKeys = nil
				break
			}
			presentation.ChapterKeys = append(presentation.ChapterKeys, chapter.Key)
		}
		presentation.Icons = presentationIcons(card.Content.Chapters)
		presentation.Labels = presentationLabels(card.Content.Chapters)
		presentation.WebIcons, presentation.Streams = presentationSources(card.Content.Chapters)
	}
	return CardTitleInfo{Title: title, UpdatedAt: card.UpdatedAt, Presentation: presentation}, nil
}

// presentationIcons keeps at most a few thousand bounded icon references; a
// chapter without its own icon uses its first track's, as card details do.
func presentationIcons(chapters []detailNode) map[[2]string]string {
	icons := make(map[[2]string]string)
	for _, chapter := range chapters {
		key := safeDetailKey(chapter.Key)
		if key == "" || len(chapter.Tracks) > 1000 || len(icons) > 5000 {
			continue
		}
		own := detailIcon(chapter.Display.Icon)
		for _, track := range chapter.Tracks {
			icon := detailIcon(track.Display.Icon)
			if trackKey := safeDetailKey(track.Key); trackKey != "" && icon != "" {
				icons[[2]string{key, trackKey}] = icon
			}
			if own == "" {
				own = icon
			}
		}
		if own != "" {
			icons[[2]string{key, ""}] = own
		}
	}
	return icons
}

// presentationSources marks web icons and stream tracks with the same chapter
// fallback as presentationIcons. No address is kept here.
func presentationSources(chapters []detailNode) (map[[2]string]bool, map[[2]string]bool) {
	web, streams := make(map[[2]string]bool), make(map[[2]string]bool)
	for _, chapter := range chapters {
		if len(web)+len(streams) <= 10000 {
			markChapterSources(web, streams, chapter)
		}
	}
	return web, streams
}

func markChapterSources(web, streams map[[2]string]bool, chapter detailNode) {
	key := safeDetailKey(chapter.Key)
	if key == "" || len(chapter.Tracks) > 1000 {
		return
	}
	hasIcon := WebAddress(chapter.Display.IconURL) != ""
	web[[2]string{key, ""}] = hasIcon
	hasIcon = hasIcon || detailIcon(chapter.Display.Icon) != ""
	for _, track := range chapter.Tracks {
		trackKey := safeDetailKey(track.Key)
		if trackKey == "" {
			continue
		}
		trackWeb := WebAddress(track.Display.IconURL) != ""
		if trackWeb {
			web[[2]string{key, trackKey}] = true
		}
		if track.Type == "stream" {
			streams[[2]string{key, trackKey}] = true
		}
		if !hasIcon {
			web[[2]string{key, ""}], hasIcon = trackWeb, trackWeb || detailIcon(track.Display.Icon) != ""
		}
	}
	if !web[[2]string{key, ""}] {
		delete(web, [2]string{key, ""})
	}
}

// ValidCardTitle matches the public projection's text bound, without truncating
// a different title into a plausible name. Rendering still uses escaped text.
func ValidCardTitle(title string) bool {
	return strings.TrimSpace(title) != "" && len(title) <= 512 && utf8.ValidString(title) && !strings.ContainsFunc(title, unicode.IsControl)
}

// ValidCardVersion preserves an opaque change hint, not a sortable timestamp.
func ValidCardVersion(version string) bool {
	return len(version) <= 128 && utf8.ValidString(version) && !strings.ContainsFunc(version, unicode.IsControl)
}
