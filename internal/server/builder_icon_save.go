package server

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// BuilderIconSaving saves Pixel Lab's icons in the account's uploads and names them
// locally.
type BuilderIconSaving interface {
	SaveIcon(ctx context.Context, in studio.NewIcon) (studio.SavedIcon, error)
	NameIcon(ctx context.Context, mediaID, name string) error
}

// BuilderIconSaveRequest is one Pixel Lab icon. Format "rgba" is 16×16 non-premultiplied
// RGBA pixels, which the server writes as a PNG; "gif" is a 16×16 GIF of at most 60
// frames. Data is standard base64. Name is an optional local name.
type BuilderIconSaveRequest struct {
	Format string `json:"format"`
	Data   string `json:"data"`
	Name   string `json:"name,omitempty"`
}

// BuilderSavedIcon is the icon in the account: Reused when it was there already, so
// nothing was uploaded. ImageURL is its image on this server.
type BuilderSavedIcon struct {
	Ref      string `json:"ref"`
	MediaID  string `json:"media_id"`
	ImageURL string `json:"image_url"`
	Reused   bool   `json:"reused"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Frames   int    `json:"frames"`
}

// BuilderPictureRequest asks for the picture at a web address, to make an icon from.
type BuilderPictureRequest struct {
	URL string `json:"url"`
}

// BuilderIconNameRequest names an uploaded icon locally; "" removes the name.
type BuilderIconNameRequest struct {
	Name string `json:"name"`
}

func (a *accountHandlers) saveBuilderIcon(w http.ResponseWriter, r *http.Request) {
	var input BuilderIconSaveRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(input.Data)
	if err != nil {
		apiError(w, http.StatusBadRequest, "icon_invalid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	saved, err := a.opts.Builder.SaveIcon(ctx, studio.NewIcon{Format: input.Format, Data: data, Name: input.Name})
	if err != nil {
		iconError(w, err)
		return
	}
	ref := "yoto:#" + saved.MediaID
	replyJSON(w, http.StatusOK, BuilderSavedIcon{Ref: ref, MediaID: saved.MediaID, ImageURL: a.artworkURL(yoto.IconImageURL(ref), ""),
		Reused: saved.Reused, Width: saved.Pixels.Width, Height: saved.Pixels.Height, Frames: saved.Pixels.Frames})
}

func (a *accountHandlers) nameBuilderIcon(w http.ResponseWriter, r *http.Request) {
	var input BuilderIconNameRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	if err := a.opts.Builder.NameIcon(r.Context(), r.PathValue("mediaId"), input.Name); err != nil {
		iconError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fetchBuilderPicture answers the picture's own bytes, a PNG, JPEG, GIF or WebP (never
// anything scriptable), for the page to cut and shrink. Nothing is kept.
func (a *accountHandlers) fetchBuilderPicture(w http.ResponseWriter, r *http.Request) {
	var input BuilderPictureRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	data, kind, err := a.opts.Builder.FetchPicture(r.Context(), input.URL)
	if err != nil {
		iconError(w, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// iconError answers Pixel Lab's own codes, then the builder's. Yoto refusing an upload for
// any reason but sign-in or scope is icon_upload_failed.
func iconError(w http.ResponseWriter, err error) {
	var upstream *yoto.APIError
	switch {
	case errors.Is(err, studio.ErrIconInvalid):
		apiError(w, http.StatusBadRequest, "icon_invalid")
	case errors.Is(err, studio.ErrIconNotFound):
		apiError(w, http.StatusNotFound, "icon_not_found")
	case errors.Is(err, studio.ErrPictureUnavailable):
		apiError(w, http.StatusBadGateway, "picture_unavailable")
	case errors.Is(err, studio.ErrPictureNotImage):
		apiError(w, http.StatusUnprocessableEntity, "picture_not_image")
	case errors.Is(err, studio.ErrPictureTooLarge):
		apiError(w, http.StatusUnprocessableEntity, "picture_too_large")
	case errors.Is(err, studio.ErrIconTooLarge):
		apiError(w, http.StatusUnprocessableEntity, "icon_too_large")
	case errors.Is(err, studio.ErrConvertBusy):
		apiError(w, http.StatusTooManyRequests, "convert_busy")
	case errors.Is(err, studio.ErrNoStreamCheck):
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
	case errors.As(err, &upstream) && !errors.Is(err, yoto.ErrSignInRequired) && !errors.Is(err, yoto.ErrScopeMissing):
		apiError(w, http.StatusBadGateway, "icon_upload_failed")
	default:
		builderError(w, err)
	}
}
