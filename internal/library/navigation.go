package library

import (
	"errors"

	"kitandbard/internal/yoto"
)

var ErrNavigationUnavailable = errors.New("chapter or position unavailable")

type NavigationInput struct {
	Action     string
	ChapterKey string
	TrackKey   string
	Seconds    *int
	// Position is how far into the current track the player is now, in seconds; nil when
	// unknown. Previous restarts the track from RestartAfter on.
	Position *int64
}

// RestartAfter is how far into a track Previous restarts it instead of going back.
const RestartAfter = 10

// NavigationSelection never interprets opaque keys or skips empty chapters.
func NavigationSelection(detail yoto.CardDetail, input NavigationInput) (yoto.CardSelection, error) {
	invalid := yoto.CardSelection{}
	if !detail.ContentsAvailable || input.ChapterKey == "" || input.TrackKey == "" {
		return invalid, ErrNavigationUnavailable
	}
	selections := detailSelections(detail)
	if !selections[input.ChapterKey][input.TrackKey] {
		return invalid, ErrNavigationUnavailable
	}
	index := chapterIndex(detail, input.ChapterKey)
	if index < 0 {
		return invalid, ErrNavigationUnavailable
	}
	if input.Action == "seek" {
		return seekSelection(detail, input)
	}
	if input.Seconds != nil {
		return invalid, ErrNavigationUnavailable
	}
	switch input.Action {
	case "next":
		return chapterStart(detail, selections, index+1)
	case "previous":
		return previousSelection(detail, selections, index, input)
	case "restart":
		return chapterStart(detail, selections, index)
	default:
		return invalid, ErrNavigationUnavailable
	}
}

// previousSelection implements the Previous action: after the first ten seconds of a track, restart it;
// within them, go to the previous track in the chapter, or at a chapter's first track to
// the previous chapter's first track. At the card's very first track it restarts it.
func previousSelection(detail yoto.CardDetail, selections map[string]map[string]bool, index int, input NavigationInput) (yoto.CardSelection, error) {
	restart := func() (yoto.CardSelection, error) {
		zero := 0
		return yoto.CardSelection{CardID: detail.Card.ID, ChapterKey: input.ChapterKey, TrackKey: input.TrackKey, Revision: detail.Revision, SecondsIn: &zero}, nil
	}
	if input.Position != nil && *input.Position >= RestartAfter {
		return restart()
	}
	tracks := detail.Chapters[index].Tracks
	for i := range tracks {
		if tracks[i].Key == input.TrackKey && i > 0 {
			previous := tracks[i-1].Key
			if !selections[input.ChapterKey][previous] {
				return yoto.CardSelection{}, ErrNavigationUnavailable
			}
			return yoto.CardSelection{CardID: detail.Card.ID, ChapterKey: input.ChapterKey, TrackKey: previous, Revision: detail.Revision}, nil
		}
	}
	if index == 0 {
		return restart()
	}
	return chapterStart(detail, selections, index-1)
}

// chapterStart selects a chapter's first track.
func chapterStart(detail yoto.CardDetail, selections map[string]map[string]bool, index int) (yoto.CardSelection, error) {
	if index < 0 || index >= len(detail.Chapters) {
		return yoto.CardSelection{}, ErrNavigationUnavailable
	}
	chapter := detail.Chapters[index]
	if len(chapter.Tracks) == 0 || !selections[chapter.Key][chapter.Tracks[0].Key] {
		return yoto.CardSelection{}, ErrNavigationUnavailable
	}
	return yoto.CardSelection{CardID: detail.Card.ID, ChapterKey: chapter.Key, TrackKey: chapter.Tracks[0].Key, Revision: detail.Revision}, nil
}

func chapterIndex(detail yoto.CardDetail, key string) int {
	for i, chapter := range detail.Chapters {
		if chapter.Key == key {
			return i
		}
	}
	return -1
}

func seekSelection(detail yoto.CardDetail, input NavigationInput) (yoto.CardSelection, error) {
	if input.Seconds == nil || *input.Seconds < 0 {
		return yoto.CardSelection{}, ErrNavigationUnavailable
	}
	length, ok := detailSeekable(detail)[input.ChapterKey][input.TrackKey]
	if !ok || int64(*input.Seconds) >= length {
		return yoto.CardSelection{}, ErrNavigationUnavailable
	}
	return yoto.CardSelection{CardID: detail.Card.ID, ChapterKey: input.ChapterKey, TrackKey: input.TrackKey, Revision: detail.Revision, SecondsIn: input.Seconds}, nil
}
