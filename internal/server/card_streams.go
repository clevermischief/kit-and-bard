package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/streams"
)

// StreamSource resolves card keys to saved addresses; requests never
// carry an address.
type StreamSource interface {
	Icon(ctx context.Context, card, chapter, track string) ([]byte, string, error)
	Check(ctx context.Context, card, chapter, track string, fresh bool) (streams.Status, error)
	Listen(ctx context.Context, card, chapter, track string) (streams.Listen, error)
	Summary(ctx context.Context, refs []streams.Ref, check bool) []streams.TrackStatus
}

// StreamRequest names one stream track of a household card.
type StreamRequest struct {
	ChapterKey string `json:"chapter_key"`
	TrackKey   string `json:"track_key"`
	Fresh      bool   `json:"fresh,omitempty"`
}

// StreamStatus is the server's latest check of a stream track, without its address.
type StreamStatus struct {
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	Format      string `json:"format"`
	HTTPStatus  int    `json:"http_status"`
	ICY         bool   `json:"icy"`
	Playlist    bool   `json:"playlist"`
	HeadFailed  bool   `json:"head_failed"`
	HomeNetwork bool   `json:"home_network"`
	CheckedAt   int64  `json:"checked_at"`
	// PlayedAt is when a player was last seen streaming this track (0 if never seen).
	PlayedAt int64 `json:"played_at"`
}

// StreamListen is the stream address for the parent's own device.
type StreamListen struct {
	URL         string `json:"url"`
	Inline      bool   `json:"inline"`
	HomeNetwork bool   `json:"home_network"`
}

func (a *accountHandlers) cardWebIcon(w http.ResponseWriter, r *http.Request) {
	if a.opts.Streams == nil || !a.libraryReady(r) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	query := r.URL.Query()
	data, kind, err := a.opts.Streams.Icon(ctx, r.PathValue("id"), query.Get("chapter"), query.Get("track"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	// A web icon can change at its address; let the browser recheck soon.
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, "icon", time.Time{}, bytes.NewReader(data))
}

func (a *accountHandlers) checkCardStream(w http.ResponseWriter, r *http.Request) {
	var input StreamRequest
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	if a.opts.Streams == nil {
		apiError(w, 503, "card_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	status, err := a.opts.Streams.Check(ctx, r.PathValue("id"), input.ChapterKey, input.TrackKey, input.Fresh)
	if err != nil {
		streamError(w, err)
		return
	}
	reply := StreamStatus{
		Status: status.Status, Reason: status.Reason, Format: status.Format, HTTPStatus: status.HTTPStatus, ICY: status.ICY,
		Playlist: status.Playlist, HeadFailed: status.HeadFailed, HomeNetwork: status.HomeNetwork, CheckedAt: status.CheckedAt.UnixMilli(),
	}
	if a.opts.StreamPlays != nil {
		if played := a.opts.StreamPlays.Last(r.PathValue("id"), input.ChapterKey, input.TrackKey); !played.IsZero() {
			reply.PlayedAt = played.UnixMilli()
		}
	}
	replyJSON(w, http.StatusOK, reply)
}

func (a *accountHandlers) listenCardStream(w http.ResponseWriter, r *http.Request) {
	var input StreamRequest
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	if a.opts.Streams == nil {
		apiError(w, 503, "card_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	listen, err := a.opts.Streams.Listen(ctx, r.PathValue("id"), input.ChapterKey, input.TrackKey)
	if err != nil {
		streamError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	replyJSON(w, http.StatusOK, StreamListen{URL: listen.URL, Inline: listen.Inline, HomeNetwork: listen.HomeNetwork})
}

// WebIconPath is the dashboard address of a card item's web icon.
func WebIconPath(card, chapter, track string) string {
	query := url.Values{"chapter": {chapter}}
	if track != "" {
		query.Set("track", track)
	}
	return "/api/v1/cards/" + url.PathEscape(card) + "/web-icon?" + query.Encode()
}

// libraryReady is libraryAccess for image requests, which cannot show a status body.
func (a *accountHandlers) libraryReady(r *http.Request) bool {
	status, err := a.opts.Vault.Inspect(r.Context())
	return err == nil && (status == "ok" || status == "refreshing") && a.opts.Library != nil
}

func streamError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, streams.ErrNoStream):
		apiError(w, 404, "stream_not_found")
	case errors.Is(err, library.ErrSourceUnavailable):
		apiError(w, 503, "card_source_unavailable")
	default:
		cardDetailError(w, err)
	}
}
