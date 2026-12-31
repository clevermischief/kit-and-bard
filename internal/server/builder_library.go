package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/studio"
)

// BuilderLibraryTrack is one track of a library card, in card order. Icon is the
// reference a new card carries; IconURL is the image on this server.
type BuilderLibraryTrack struct {
	Chapter      int               `json:"chapter"`
	ChapterKey   string            `json:"chapter_key"`
	TrackKey     string            `json:"track_key"`
	ChapterTitle string            `json:"chapter_title"`
	Label        string            `json:"label"`
	Title        string            `json:"title"`
	Audio        *builder.AudioRef `json:"audio"`
	StreamURL    string            `json:"stream_url"`
	Icon         string            `json:"icon"`
	IconURL      string            `json:"icon_url"`
}

// BuilderLibraryCard is one of the household's own cards with how full it is.
type BuilderLibraryCard struct {
	RevisionCount   int64                 `json:"revision_count"`
	ChangedAt       int64                 `json:"changed_at"`
	HasDraft        bool                  `json:"has_draft"`
	ExternalChanges bool                  `json:"external_changes"`
	Archived        bool                  `json:"archived"`
	ID              string                `json:"id"`
	Title           string                `json:"title"`
	CoverURL        string                `json:"cover_url"`
	UpdatedAt       int64                 `json:"updated_at"`
	MadeHere        bool                  `json:"made_here"`
	Editable        bool                  `json:"editable"`
	CanUndo         bool                  `json:"can_undo"` // a body from before the last update made here is kept
	Chapters        int                   `json:"chapters"`
	Seconds         int                   `json:"seconds"`
	Bytes           int64                 `json:"bytes"`
	Tracks          []BuilderLibraryTrack `json:"tracks"`
}

// BuilderLibrary is the card library and the audio uploaded here, with how the read of the
// household's own cards stands.
type BuilderLibrary struct {
	Cards     []BuilderLibraryCard `json:"cards"`
	Uploads   []BuilderAudio       `json:"uploads"`
	Indexing  bool                 `json:"indexing"`
	IndexedAt int64                `json:"indexed_at"`
}

// BuilderListenRequest names one track of a library card.
type BuilderListenRequest struct {
	ChapterKey string `json:"chapter_key"`
	TrackKey   string `json:"track_key"`
}

// BuilderAudioListenRequest names audio by Yoto's reference, as a draft's chapter holds it.
type BuilderAudioListenRequest struct {
	SHA256 string `json:"sha256"`
}

// BuilderListen is a playable address for the parent's own device.
type BuilderListen struct {
	URL string `json:"url"`
}

func (a *accountHandlers) builderLibrary(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	cards, err := a.opts.Builder.Library(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	uploads, err := a.opts.Builder.Audio(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	view := BuilderLibrary{Cards: make([]BuilderLibraryCard, 0, len(cards)), Uploads: make([]BuilderAudio, 0, len(uploads))}
	view.Indexing, view.IndexedAt = builderIndexing(a.opts.Builder.IndexState())
	for _, c := range cards {
		view.Cards = append(view.Cards, a.builderLibraryCard(c))
	}
	for _, u := range uploads {
		if u.Source == "upload" {
			view.Uploads = append(view.Uploads, builderAudio(u))
		}
	}
	replyJSON(w, http.StatusOK, view)
}

func (a *accountHandlers) builderLibraryCard(c studio.LibraryCard) BuilderLibraryCard {
	card := BuilderLibraryCard{RevisionCount: c.RevisionCount, ChangedAt: c.ChangedAt, HasDraft: c.HasDraft, ExternalChanges: c.ExternalChanges, Archived: c.Archived, ID: c.ID, Title: c.Title, CoverURL: a.coverURL(c.CoverURL, c.UpdatedAt.UTC().Format(time.RFC3339Nano)),
		UpdatedAt: max(c.UpdatedAt.UnixMilli(), 0), MadeHere: c.MadeHere, Editable: c.Editable, CanUndo: c.Undo, Tracks: make([]BuilderLibraryTrack, 0, len(c.Tracks))}
	seconds, last := 0.0, -1
	for _, t := range c.Tracks {
		if t.Chapter != last {
			card.Chapters, last = card.Chapters+1, t.Chapter
		}
		if t.Audio != nil {
			seconds += t.Audio.Duration
			card.Bytes += t.Audio.FileSize
		}
		card.Tracks = append(card.Tracks, BuilderLibraryTrack{Chapter: t.Chapter, ChapterKey: t.ChapterKey, TrackKey: t.TrackKey,
			ChapterTitle: t.ChapterTitle, Label: t.Label, Title: t.Title, Audio: t.Audio, StreamURL: t.StreamURL, Icon: t.Icon,
			IconURL: a.artworkURL(t.IconURL, "")})
	}
	card.Seconds = int(seconds + 0.5)
	return card
}

// artworkURL is the address on this server for a Yoto image, fetched once into the shared
// artwork cache; "" when there is no cache or the address is not one it takes.
func (a *accountHandlers) artworkURL(raw, version string) string {
	if a.opts.Artwork == nil || raw == "" {
		return ""
	}
	return a.opts.Artwork.URL(raw, version)
}

func (a *accountHandlers) builderListen(w http.ResponseWriter, r *http.Request) {
	var input BuilderListenRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	if len(input.ChapterKey) > 128 || len(input.TrackKey) > 128 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	url, err := a.opts.Builder.ListenURL(ctx, r.PathValue("id"), input.ChapterKey, input.TrackKey)
	a.replyListen(w, url, err)
}

// replyListen answers a playable address, which is never cached, kept or logged.
func (a *accountHandlers) replyListen(w http.ResponseWriter, url string, err error) {
	switch {
	case errors.Is(err, studio.ErrNoListen):
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
	case errors.Is(err, studio.ErrNotFound):
		apiError(w, http.StatusNotFound, "track_not_found")
	case err != nil:
		builderError(w, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		replyJSON(w, http.StatusOK, BuilderListen{URL: url})
	}
}

// builderAudioListen answers a playable address for a draft's audio when one of the
// household's cards has it. Audio on no card yet answers 404: Yoto gives an address
// only for a card's track.
func (a *accountHandlers) builderAudioListen(w http.ResponseWriter, r *http.Request) {
	var input BuilderAudioListenRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	if input.SHA256 == "" || len(input.SHA256) > 128 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	url, err := a.opts.Builder.ListenAudio(ctx, input.SHA256)
	a.replyListen(w, url, err)
}

func (a *accountHandlers) editLibraryCard(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	d, err := a.opts.Builder.EditCard(ctx, r.PathValue("id"))
	if errors.Is(err, studio.ErrNotFound) {
		apiError(w, http.StatusNotFound, "card_not_found")
		return
	}
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, a.builderDraftView(d, a.opts.Builder.Limits()))
}

func (a *accountHandlers) undoLibraryCard(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	err := a.opts.Builder.UndoUpdate(ctx, r.PathValue("id"))
	switch {
	case errors.Is(err, studio.ErrNotFound):
		apiError(w, http.StatusNotFound, "nothing_to_undo")
	case err != nil:
		builderError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
