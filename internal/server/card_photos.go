package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"slices"
	"strings"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

type CardPhotoStore interface {
	CardPhotos(context.Context) (map[string]library.PhotoRef, error)
	CardPhoto(context.Context, string) ([]byte, error)
	ChangeCardPhoto(context.Context, library.PhotoChange) error
}

const photoPrefix = "/api/v1/card-photos/"

func (a *accountHandlers) photoCovers(ctx context.Context, cards []yoto.LibraryCard) []yoto.LibraryCard {
	if a.opts.Photos == nil || len(cards) == 0 {
		return cards
	}
	refs, err := a.opts.Photos.CardPhotos(ctx)
	if err != nil || len(refs) == 0 {
		return cards
	}
	result := slices.Clone(cards)
	for i, c := range result {
		ref, ok := refs[c.ID]
		if !ok {
			continue
		}
		result[i].PhotoURL = photoPrefix + ref.Key
		result[i].DigitalCoverURL = c.CoverURL
		if ref.Preferred {
			result[i].CoverURL = result[i].PhotoURL
		}
	}
	return result
}

func validPhotoKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
}

func (a *accountHandlers) sendCardPhoto(w http.ResponseWriter, r *http.Request, key string) {
	if a.opts.Photos == nil || !validPhotoKey(key) {
		http.NotFound(w, r)
		return
	}
	scope, scoped := a.opts.Library.(interface{ CurrentMembership() bool })
	generation := a.opts.Vault.AuthorizationVersion()
	if scoped && !scope.CurrentMembership() {
		http.NotFound(w, r)
		return
	}
	data, err := a.opts.Photos.CardPhoto(r.Context(), key)
	if err != nil || generation != a.opts.Vault.AuthorizationVersion() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}

func (a *accountHandlers) cardPhotoImage(w http.ResponseWriter, r *http.Request) {
	if a.libraryAccess(w, r) {
		a.sendCardPhoto(w, r, r.PathValue("key"))
	}
}

type photoInput struct {
	Action   string `json:"action"`
	Previous string `json:"previous"`
	JPEG     []byte `json:"jpeg"`
}

func croppedJPEG(data []byte) ([]byte, bool) {
	if len(data) == 0 || len(data) > 256<<10 {
		return nil, false
	}
	dim, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || dim.Width > 768 || dim.Height > 768 {
		return nil, false
	}
	picture, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	var encoded bytes.Buffer
	if jpeg.Encode(&encoded, picture, &jpeg.Options{Quality: 85}) != nil || encoded.Len() > 256<<10 {
		return nil, false
	}
	return encoded.Bytes(), true
}

func preparePhotoChange(id, previous string, input photoInput) (library.PhotoChange, bool) {
	change := library.PhotoChange{CardID: id, Previous: previous, Action: input.Action}
	if input.Action == "save" {
		var ok bool
		change.JPEG, ok = croppedJPEG(input.JPEG)
		if !ok {
			return change, false
		}
	} else if previous == "" || len(input.JPEG) != 0 || (input.Action != "photo" && input.Action != "digital" && input.Action != "delete") {
		return change, false
	}
	return change, true
}

func (a *accountHandlers) editablePhotoCard(ctx context.Context, id string) bool {
	snapshot, err := a.opts.Library.Current(ctx)
	if err != nil || a.giftHidden(id) {
		return false
	}
	if snapshot.QuarantineEnabled && slices.ContainsFunc(snapshot.Held, func(c library.QuarantinedCard) bool { return c.Gift.ID == id }) {
		return false
	}
	return slices.ContainsFunc(snapshot.Cards, func(c yoto.LibraryCard) bool { return c.ID == id })
}

func (a *accountHandlers) changeCardPhoto(w http.ResponseWriter, r *http.Request) {
	var input photoInput
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	id := r.PathValue("id")
	if a.opts.Photos == nil || !yoto.ValidCardID(id) {
		http.NotFound(w, r)
		return
	}
	previous := strings.TrimPrefix(input.Previous, photoPrefix)
	if previous != "" && !validPhotoKey(previous) {
		apiError(w, 400, "invalid_photo")
		return
	}
	generation := a.opts.Vault.AuthorizationVersion()
	if !a.editablePhotoCard(r.Context(), id) {
		apiError(w, 409, "photo_changed")
		return
	}
	change, ok := preparePhotoChange(id, previous, input)
	if !ok {
		apiError(w, 400, "invalid_photo")
		return
	}
	var random [32]byte
	if _, err := io.ReadFull(a.opts.Random, random[:]); err != nil {
		apiError(w, 503, "photo_unavailable")
		return
	}
	if generation != a.opts.Vault.AuthorizationVersion() {
		apiError(w, 409, "photo_changed")
		return
	}
	change.Key = hex.EncodeToString(random[:])
	if err := a.opts.Photos.ChangeCardPhoto(r.Context(), change); err != nil {
		if errors.Is(err, library.ErrPhotoChanged) {
			apiError(w, 409, "photo_changed")
			return
		}
		apiError(w, 503, "photo_unavailable")
		return
	}
	url := photoPrefix + change.Key
	if input.Action == "delete" {
		url = ""
	}
	replyJSON(w, 200, struct {
		URL string `json:"url"`
	}{url})
}
