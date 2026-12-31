package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// UploadedCover is Yoto's answer to a cover upload. MediaURL is what a card's
// metadata.cover.imageL carries.
type UploadedCover struct {
	MediaID  string
	MediaURL string
	Raw      json.RawMessage // the whole coverImage object, for discovery
}

// UploadCover uploads a card cover picture for this account (needs user:content:manage).
// The picture is sent as raw bytes and Yoto converts it; it is expected to be cut to the
// card's shape already, so no coverType is sent (the card already defines the shape).
func (a API) UploadCover(ctx context.Context, accessToken string, data []byte, contentType string) (UploadedCover, error) {
	var r struct {
		CoverImage json.RawMessage `json:"coverImage"`
	}
	ar := apiRequest{method: http.MethodPost, path: "/media/coverImage/user/me/upload?autoconvert=true", body: data, contentType: contentType}
	if err := a.doJSON(ctx, accessToken, ar, &r); err != nil {
		return UploadedCover{}, err
	}
	var cover struct {
		MediaID  string `json:"mediaId"`
		MediaURL string `json:"mediaUrl"`
	}
	if err := json.Unmarshal(r.CoverImage, &cover); err != nil || cover.MediaURL == "" {
		return UploadedCover{}, errors.New("yoto POST /media/coverImage/user/me/upload: no media URL in the answer")
	}
	return UploadedCover{MediaID: cover.MediaID, MediaURL: cover.MediaURL, Raw: r.CoverImage}, nil
}

// uploadedCoverHost is where Yoto keeps uploaded covers.
const uploadedCoverHost = "card-content.yotoplay.com"

// UploadedCoverURL is raw when it is an uploaded cover's address on Yoto, else "".
// A draft carries it as its cover, beside the ready-made covers' names.
func UploadedCoverURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || u.Scheme != "https" || u.Host != uploadedCoverHost || u.User != nil || len(u.Path) < 2 || u.Fragment != "" {
		return ""
	}
	return raw
}

// ValidDraftCover reports whether a draft's cover is a ready-made choice or an uploaded
// cover's address.
func ValidDraftCover(cover string) bool {
	return ValidCoverChoice(cover) || UploadedCoverURL(cover) != ""
}

// CoverImageURL is what a card's metadata.cover.imageL carries for a resolved draft cover:
// a ready-made cover's address or the uploaded cover's own, "" for anything else.
func CoverImageURL(cover string) string {
	if u := UploadedCoverURL(cover); u != "" {
		return u
	}
	return DefaultCoverURL(cover)
}
