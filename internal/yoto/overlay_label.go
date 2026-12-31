package yoto

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The player draws a chapter's or track's overlayLabel on its screen, not its
// place in the card. The two can differ, for example with an
// unlabelled introduction first, then "1"; letters such as "S"; or no labels at
// all. Which label a multi-track chapter shows on hardware is not verified:
// a track's own label is taken first, then its chapter's, as for icons.

// maxLabelRunes bounds a label kept for display. The builder allows 12.
const maxLabelRunes = 16

// PlayerLabel returns a card's overlayLabel as the player would draw it, or ""
// when there is none or it is not plain short text.
func PlayerLabel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 4*maxLabelRunes || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxLabelRunes ||
		strings.ContainsFunc(value, unicode.IsControl) {
		return ""
	}
	return value
}

// chapterLabel is the chapter's own label, else its single track's.
func chapterLabel(chapter detailNode) string {
	if label := PlayerLabel(chapter.OverlayLabel); label != "" {
		return label
	}
	if len(chapter.Tracks) == 1 {
		return PlayerLabel(chapter.Tracks[0].OverlayLabel)
	}
	return ""
}

// presentationLabels maps {chapter, track} and {chapter, ""} keys to labels,
// bounded like presentationIcons.
func presentationLabels(chapters []detailNode) map[[2]string]string {
	labels := make(map[[2]string]string)
	for _, chapter := range chapters {
		key := safeDetailKey(chapter.Key)
		if key == "" || len(chapter.Tracks) > 1000 || len(labels) > 5000 {
			continue
		}
		if label := chapterLabel(chapter); label != "" {
			labels[[2]string{key, ""}] = label
		}
		for _, track := range chapter.Tracks {
			if trackKey, label := safeDetailKey(track.Key), PlayerLabel(track.OverlayLabel); trackKey != "" && label != "" {
				labels[[2]string{key, trackKey}] = label
			}
		}
	}
	return labels
}

// Label is what the player draws for this chapter and track: the track's own
// label, else the chapter's; "" when the card gives none (the player then
// shows no number).
func (p *CardPresentation) Label(chapter, track string) string {
	if p == nil || chapter == "" {
		return ""
	}
	if track != "" {
		if label := p.Labels[[2]string{chapter, track}]; label != "" {
			return label
		}
	}
	return p.Labels[[2]string{chapter, ""}]
}

// PlayedLabel is Label for card details: the track's label, else its chapter's.
func PlayedLabel(chapter CardChapter, track CardTrack) string {
	if track.Label != "" {
		return track.Label
	}
	return chapter.Label
}

// DetailChaptersFromSource projects chapters again from a kept card body, so
// details cached before labels were read gain them without another Yoto read.
func DetailChaptersFromSource(source json.RawMessage) ([]CardChapter, bool) {
	var body struct {
		Card *struct {
			Content *struct {
				Chapters *[]detailNode `json:"chapters"`
			} `json:"content"`
		} `json:"card"`
	}
	if len(source) == 0 || json.Unmarshal(source, &body) != nil || body.Card == nil || body.Card.Content == nil || body.Card.Content.Chapters == nil {
		return nil, false
	}
	chapters, err := detailChapters(*body.Card.Content.Chapters)
	return chapters, err == nil
}
