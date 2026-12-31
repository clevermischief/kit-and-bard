package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"kitandbard/internal/media"
)

// StudioMediaFiles keeps, reads and deletes Studio's working files.
type StudioMediaFiles interface {
	List(ctx context.Context) ([]media.Item, error)
	Save(ctx context.Context, kind, name, contentType string, r io.Reader) (media.Item, error)
	Open(ctx context.Context, id int64) (*os.File, media.Item, error)
	Delete(ctx context.Context, id int64) error
}

// StudioMediaSettings is whether files are kept, and how much.
type StudioMediaSettings interface {
	Available() bool
	Settings(ctx context.Context) (media.Settings, error)
	SaveSettings(ctx context.Context, s media.Settings) error
	Usage(ctx context.Context) (int64, error)
}

// StudioMedia is the Studio file store.
type StudioMedia interface {
	StudioMediaFiles
	StudioMediaSettings
}

// StudioMediaItem is one kept file; URL reads it from this server.
type StudioMediaItem struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"` // "audio", "picture" or "cover"
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
	CreatedAt   int64  `json:"created_at"`
	UsedAt      int64  `json:"used_at"`
	URL         string `json:"url"`
}

// StudioMediaList is the kept files with the settings and what they use. Available is
// false when the deployment turned the store off (a hosted Studio), whatever Enabled says.
type StudioMediaList struct {
	Available  bool              `json:"available"`
	Enabled    bool              `json:"enabled"`
	LimitBytes int64             `json:"limit_bytes"` // 0 is no limit
	UsedBytes  int64             `json:"used_bytes"`
	Items      []StudioMediaItem `json:"items"`
}

// StudioMediaSettingsRequest changes the parent's choices.
type StudioMediaSettingsRequest struct {
	Enabled    bool  `json:"enabled"`
	LimitBytes int64 `json:"limit_bytes"`
}

// transferTime bounds sending or reading one Studio file, past the server's usual timeouts.
const transferTime = 30 * time.Minute

func (a *accountHandlers) mountStudioMedia(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/studio/media", a.require(true, http.HandlerFunc(a.studioMediaList)))
	mux.Handle("POST "+studioMediaUpload, a.require(true, http.HandlerFunc(a.saveStudioMedia)))
	mux.Handle("PUT /api/v1/studio/media/settings", a.require(true, http.HandlerFunc(a.saveStudioMediaSettings)))
	mux.Handle("GET /api/v1/studio/media/{id}/file", a.require(true, http.HandlerFunc(a.studioMediaFile)))
	mux.Handle("DELETE /api/v1/studio/media/{id}", a.require(true, http.HandlerFunc(a.deleteStudioMedia)))
}

func (a *accountHandlers) mediaReady(w http.ResponseWriter) bool {
	if a.opts.Media == nil {
		apiError(w, http.StatusServiceUnavailable, "media_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) studioMediaList(w http.ResponseWriter, r *http.Request) {
	if !a.mediaReady(w) {
		return
	}
	m := a.opts.Media
	set, err := m.Settings(r.Context())
	if err != nil {
		mediaError(w, err)
		return
	}
	out := StudioMediaList{Available: m.Available(), Enabled: set.Enabled, LimitBytes: set.LimitBytes, Items: []StudioMediaItem{}}
	if out.UsedBytes, err = m.Usage(r.Context()); err != nil {
		mediaError(w, err)
		return
	}
	items, err := m.List(r.Context())
	if err != nil {
		mediaError(w, err)
		return
	}
	for _, it := range items {
		out.Items = append(out.Items, studioMediaItem(it))
	}
	replyCompressedJSON(w, r, http.StatusOK, out)
}

func studioMediaItem(it media.Item) StudioMediaItem {
	return StudioMediaItem{ID: it.ID, Kind: it.Kind, Name: it.Name, ContentType: it.ContentType, Bytes: it.Bytes,
		CreatedAt: it.CreatedAt.UnixMilli(), UsedAt: it.UsedAt.UnixMilli(), URL: "/api/v1/studio/media/" + strconv.FormatInt(it.ID, 10) + "/file"}
}

// saveStudioMedia keeps the request body, a file sent as it is, under ?kind= and ?name=.
func (a *accountHandlers) saveStudioMedia(w http.ResponseWriter, r *http.Request) {
	if !a.mediaReady(w) {
		return
	}
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(a.opts.Now().Add(transferTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	q := r.URL.Query()
	it, err := a.opts.Media.Save(r.Context(), q.Get("kind"), q.Get("name"), r.Header.Get("Content-Type"), r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		err = media.ErrInvalid
	}
	if err != nil {
		mediaError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, studioMediaItem(it))
}

func (a *accountHandlers) saveStudioMediaSettings(w http.ResponseWriter, r *http.Request) {
	var input StudioMediaSettingsRequest
	if !a.mediaReady(w) || !readJSON(w, r, &input) {
		return
	}
	if err := a.opts.Media.SaveSettings(r.Context(), media.Settings{Enabled: input.Enabled, LimitBytes: input.LimitBytes}); err != nil {
		mediaError(w, err)
		return
	}
	a.studioMediaList(w, r)
}

// studioMediaFile answers a kept file as a download the page may show or play: its own
// type, never sniffed, in a sandbox, so nothing in it runs as this site.
func (a *accountHandlers) studioMediaFile(w http.ResponseWriter, r *http.Request) {
	id, ok := mediaID(w, r)
	if !ok || !a.mediaReady(w) {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(transferTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	f, it, err := a.opts.Media.Open(r.Context(), id)
	if err != nil {
		mediaError(w, err)
		return
	}
	defer func() { _ = f.Close() }()
	h := w.Header()
	h.Set("Content-Type", it.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", it.CreatedAt, f)
}

func (a *accountHandlers) deleteStudioMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := mediaID(w, r)
	if !ok || !a.mediaReady(w) {
		return
	}
	if err := a.opts.Media.Delete(r.Context(), id); err != nil {
		mediaError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func mediaID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "media_not_found")
		return 0, false
	}
	return id, true
}

func mediaError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, media.ErrDisabled):
		apiError(w, http.StatusConflict, "media_off")
	case errors.Is(err, media.ErrFull):
		apiError(w, http.StatusInsufficientStorage, "media_full")
	case errors.Is(err, media.ErrInvalid):
		apiError(w, http.StatusBadRequest, "media_invalid")
	case errors.Is(err, media.ErrNotFound):
		apiError(w, http.StatusNotFound, "media_not_found")
	default:
		apiError(w, http.StatusServiceUnavailable, "media_unavailable")
	}
}
