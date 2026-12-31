package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/streams"
)

// StreamPlaySource is when a player was last seen streaming a track.
type StreamPlaySource interface {
	Last(card, chapter, track string) time.Time
}

type streamIndex interface {
	StreamTracks(context.Context) ([]library.StreamRef, error)
}

// CardStreamHealth summarises one card's stream tracks for library badges.
type CardStreamHealth struct {
	CardID    string `json:"card_id"`
	Streams   int    `json:"streams"`
	Problems  int    `json:"problems"`
	Unchecked int    `json:"unchecked"`
	CheckedAt int64  `json:"checked_at"`
	PlayedAt  int64  `json:"played_at"`
}

// LibraryStreams lists household cards that have stream tracks.
type LibraryStreams struct {
	Cards []CardStreamHealth `json:"cards"`
}

func (a *accountHandlers) libraryStreams(w http.ResponseWriter, r *http.Request) {
	a.replyLibraryStreams(w, r, false)
}

func (a *accountHandlers) checkLibraryStreams(w http.ResponseWriter, r *http.Request) {
	a.replyLibraryStreams(w, r, true)
}

func (a *accountHandlers) replyLibraryStreams(w http.ResponseWriter, r *http.Request, check bool) {
	if !a.libraryAccess(w, r) {
		return
	}
	index, ok := a.opts.Library.(streamIndex)
	if !ok || a.opts.Streams == nil {
		replyJSON(w, http.StatusOK, LibraryStreams{Cards: []CardStreamHealth{}})
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(60 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, 503, "library_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	tracks, err := index.StreamTracks(ctx)
	if err != nil {
		apiError(w, 503, "library_unavailable")
		return
	}
	refs := make([]streams.Ref, len(tracks))
	for i, track := range tracks {
		refs[i] = streams.Ref{Card: track.Card, Chapter: track.Chapter, Track: track.Track}
	}
	replyJSON(w, http.StatusOK, LibraryStreams{Cards: a.streamHealth(a.opts.Streams.Summary(ctx, refs, check))})
}

func (a *accountHandlers) streamHealth(results []streams.TrackStatus) []CardStreamHealth {
	health := []CardStreamHealth{}
	position := map[string]int{}
	for _, result := range results {
		index, seen := position[result.Card]
		if !seen {
			index = len(health)
			position[result.Card] = index
			health = append(health, CardStreamHealth{CardID: result.Card})
		}
		card := &health[index]
		card.Streams++
		switch {
		case !result.Known:
			card.Unchecked++
		case result.Status.Status != "up":
			card.Problems++
		}
		if result.Known {
			card.CheckedAt = max(card.CheckedAt, result.CheckedAt.UnixMilli())
		}
		if a.opts.StreamPlays != nil {
			if played := a.opts.StreamPlays.Last(result.Card, result.Chapter, result.Track); !played.IsZero() {
				card.PlayedAt = max(card.PlayedAt, played.UnixMilli())
			}
		}
	}
	return health
}
