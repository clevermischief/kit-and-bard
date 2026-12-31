package builder

import (
	"fmt"
	"strconv"
	"strings"

	"kitandbard/internal/yoto"
)

// resumeTimeout is what the Yoto app writes on its own MYO cards (seconds).
const resumeTimeout = 2592000

// Part is one card of a draft: its position among the cards and its items, in order.
type Part struct {
	Number int    // 1-based
	Of     int    // how many cards the draft makes
	Items  []Item // never empty
}

// Plan spreads a draft's items, in order, over as few cards as the limits allow: a new
// card starts when the next item would pass the track count or the card's total length or
// size. A single item never exceeds a card, because Validate refuses tracks longer
// than a track may be and uploads are refused over the file limit.
func Plan(items []Item, lim Limits) []Part {
	var parts []Part
	var current []Item
	seconds, bytes, tracks := 0.0, int64(0), 0
	for _, it := range items {
		full := tracks+it.TrackCount() > lim.Tracks || seconds+it.Seconds() > lim.CardSeconds ||
			(lim.CardBytes > 0 && bytes+it.Bytes() > lim.CardBytes)
		if len(current) > 0 && full {
			parts = append(parts, Part{Items: current})
			current, seconds, bytes, tracks = nil, 0, 0, 0
		}
		current = append(current, it)
		seconds += it.Seconds()
		bytes += it.Bytes()
		tracks += it.TrackCount()
	}
	if len(current) > 0 {
		parts = append(parts, Part{Items: current})
	}
	for i := range parts {
		parts[i].Number, parts[i].Of = i+1, len(parts)
	}
	return parts
}

// Card assembles one card body: one chapter per item, holding its single track, numbered
// from 1. cardID is empty for a new card, or the card being replaced. The title is the
// one the parent sees for this card, such as "Title (1 of 3)" from the page.
func Card(cardID, title, description string, items []Item, lim Limits) (yoto.Card, error) {
	draft := Draft{Title: title, Items: items}
	if p := Validate(draft, lim); len(p) > 0 {
		return yoto.Card{}, p
	}
	if len(items) > lim.Tracks {
		return yoto.Card{}, fmt.Errorf("%w: %d items on one card; plan the draft first", ErrInvalid, len(items))
	}
	card := yoto.Card{
		CardID:   cardID,
		Title:    strings.TrimSpace(title),
		Metadata: yoto.CardMetadata{Description: strings.TrimSpace(description)},
		Content: yoto.CardContent{
			PlaybackType: "linear", Version: "1", Config: yoto.ContentConfig{ResumeTimeout: resumeTimeout},
		},
	}
	for i, it := range items {
		if it.Kept != nil || it.Chapter != "" {
			return yoto.Card{}, fmt.Errorf("%w: chapter %d belongs to an edited card", ErrInvalid, i+1)
		}
		ch := Chapter(i+1, it)
		card.Content.Chapters = append(card.Content.Chapters, ch)
		card.Metadata.Media.Duration += ch.Duration
		card.Metadata.Media.FileSize += ch.FileSize
	}
	return card, nil
}

// Chapter is item n as a chapter: one track, or its Tracks. Tracks show their own
// icon or else the item's, as the Yoto app does when a track has no icon of its own, and
// the item's label, or n when it has none. Keys stay plain numbers whatever the label says.
func Chapter(n int, it Item) yoto.Chapter {
	label := strings.TrimSpace(it.Label)
	if label == "" {
		label = strconv.Itoa(n)
	}
	display := itemDisplay(it.Icon, it.WebIcon, nil)
	title := strings.TrimSpace(it.Title)
	ch := yoto.Chapter{Key: fmt.Sprintf("%02d", n), Title: title, OverlayLabel: label, Display: display}
	if len(it.Tracks) == 0 {
		ch.Tracks = []yoto.Track{SourceTrack(1, label, display, Track{Title: title, Audio: it.Audio, Stream: it.Stream})}
	}
	for j, t := range it.Tracks {
		ch.Tracks = append(ch.Tracks, SourceTrack(j+1, label, itemDisplay(t.Icon, t.WebIcon, display), t))
	}
	for _, t := range ch.Tracks {
		ch.Duration += t.Duration
		ch.FileSize += t.FileSize
	}
	return ch
}

func itemDisplay(icon, webIcon string, fallback *yoto.Display) *yoto.Display {
	if icon == "" && webIcon == "" {
		return fallback
	}
	return &yoto.Display{Icon16x16: icon, IconURL16x16: webIcon}
}

// SourceTrack is track n of a chapter, t's upload Yoto transcoded or its stream, showing
// the chapter's label and the given icon.
func SourceTrack(n int, label string, display *yoto.Display, t Track) yoto.Track {
	track := yoto.Track{Key: fmt.Sprintf("%02d", n), Title: strings.TrimSpace(t.Title), OverlayLabel: label, Display: display}
	stream := t.Stream
	if a := t.Audio; a != nil {
		track.Type, track.Format, track.Channels = "audio", a.Format, a.Channels
		track.TrackURL = "yoto:#" + a.SHA256
		track.Duration, track.FileSize = max(a.Duration, 1), a.FileSize // a silent clip reports 0 s
		return track
	}
	// No duration or file size on a stream track, or the card fails to link, and none
	// on its chapter either: how long it plays is the player's choice. A stream
	// chapter without a length is not yet tested on a player. Without a checked
	// format, use the fallback format known to play on stream cards.
	track.Type, track.Format, track.Channels, track.TrackURL = "stream", stream.Format, "mono", stream.URL
	if track.Format == "" {
		track.Format = "mp3"
	}
	return track
}
