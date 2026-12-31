package yoto

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// NewUploadHTTPClient returns the client for PUTs to presigned upload URLs: the same limits
// as the API client except the overall timeout, which has to cover a 100 MB file.
func NewUploadHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			ResponseHeaderTimeout: 2 * time.Minute,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          4,
			IdleConnTimeout:       90 * time.Second,
		},
	}
}

// AudioFile is one file to upload.
type AudioFile struct {
	Body        io.Reader
	Size        int64
	ContentType string // e.g. "audio/mpeg"
}

// UploadAudio PUTs one file to its presigned URL (step 2 of the transcode pipeline). The URL
// carries its own authorisation, so no access token is sent, and only Content-Type is set:
// the bucket's CORS answer allows no other header.
func UploadAudio(ctx context.Context, hc *http.Client, slot UploadSlot, f AudioFile) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, slot.URL, f.Body)
	if err != nil {
		return errors.New("audio upload: bad upload URL") // the error would quote the URL
	}
	req.ContentLength = f.Size
	req.Header.Set("Content-Type", f.ContentType)
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("audio upload: %w", redactURLError(err))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("audio upload: HTTP %d", resp.StatusCode)
	}
	return nil
}

// Transcode is Yoto's result for one uploaded file (step 3). Raw keeps the whole answer for
// discovery; the typed fields are what a card needs.
type Transcode struct {
	SHA256 string
	Info   TranscodedInfo
	Raw    json.RawMessage
}

// TranscodedInfo describes the transcoded file. Channels arrives as a word or as a count.
type TranscodedInfo struct {
	Duration float64         `json:"duration"`
	FileSize int64           `json:"fileSize"`
	Format   string          `json:"format"`
	Channels json.RawMessage `json:"channels"`
}

// ChannelsWord is the channels value as a card track wants it: "mono" or "stereo".
func (i TranscodedInfo) ChannelsWord() string {
	var s string
	if json.Unmarshal(i.Channels, &s) == nil && (s == "mono" || s == "stereo") {
		return s
	}
	var n int
	if json.Unmarshal(i.Channels, &n) == nil && n == 1 {
		return "mono"
	}
	return "stereo"
}

// Transcoded asks whether an upload has finished transcoding. ready is false while Yoto is
// still working (HTTP 202, or an answer without a SHA-256 yet). loudnorm false keeps the
// file's own loudness. The effect of enabling normalization is unknown.
func (a API) Transcoded(ctx context.Context, accessToken, uploadID string, loudnorm bool) (t Transcode, ready bool, err error) {
	var r struct {
		Transcode json.RawMessage `json:"transcode"`
	}
	path := "/media/upload/" + url.PathEscape(uploadID) + "/transcoded?loudnorm=" + strconv.FormatBool(loudnorm)
	if err := a.getJSON(ctx, accessToken, path, &r); err != nil {
		return Transcode{}, false, err
	}
	if len(r.Transcode) == 0 || string(r.Transcode) == "null" {
		return Transcode{}, false, nil
	}
	var fields struct {
		SHA256 string         `json:"transcodedSha256"`
		Info   TranscodedInfo `json:"transcodedInfo"`
	}
	if err := json.Unmarshal(r.Transcode, &fields); err != nil {
		return Transcode{}, false, fmt.Errorf("yoto GET %s: decode: %w", path, err)
	}
	if fields.SHA256 == "" {
		return Transcode{}, false, nil
	}
	return Transcode{SHA256: fields.SHA256, Info: fields.Info, Raw: r.Transcode}, true, nil
}

// PublicIcon is one of Yoto's public 16×16 display icons; cards refer to it as
// "yoto:#<MediaID>".
type PublicIcon struct {
	MediaID string `json:"mediaId"`
	Title   string `json:"title"`
}

// PublicIcons lists Yoto's public display icons (needs user:icons:manage).
func (a API) PublicIcons(ctx context.Context, accessToken string) ([]PublicIcon, error) {
	var r struct {
		DisplayIcons []PublicIcon `json:"displayIcons"`
	}
	if err := a.getJSON(ctx, accessToken, "/media/displayIcons/user/yoto", &r); err != nil {
		return nil, err
	}
	return r.DisplayIcons, nil
}

// UserIcon is an icon this account uploaded. It has no title.
type UserIcon struct {
	MediaID   string `json:"mediaId"`
	CreatedAt string `json:"createdAt"` // RFC 3339 as Yoto sent it; one bad time must not lose the list
}

// UserIcons lists the icons this account uploaded (needs user:icons:manage).
func (a API) UserIcons(ctx context.Context, accessToken string) ([]UserIcon, error) {
	var r struct {
		DisplayIcons []UserIcon `json:"displayIcons"`
	}
	if err := a.getJSON(ctx, accessToken, "/media/displayIcons/user/me", &r); err != nil {
		return nil, err
	}
	return r.DisplayIcons, nil
}

// UploadedIcon is Yoto's answer to an icon upload. New is false when the account uploaded
// the same image before: Yoto then answers with the earlier icon.
type UploadedIcon struct {
	MediaID       string
	DisplayIconID string
	New           bool
	Raw           json.RawMessage // the whole displayIcon object, for discovery
}

// UploadIcon uploads a display icon for this account (needs user:icons:manage). With
// autoConvert false Yoto takes only a 16×16 PNG with an alpha channel or a 16×16 GIF and
// keeps it as sent; with true it resizes the picture and may darken it (yoto.dev).
func (a API) UploadIcon(ctx context.Context, accessToken string, data []byte, contentType string, autoConvert bool) (UploadedIcon, error) {
	var r struct {
		DisplayIcon json.RawMessage `json:"displayIcon"`
	}
	path := "/media/displayIcons/user/me/upload?autoConvert=" + strconv.FormatBool(autoConvert)
	ar := apiRequest{method: http.MethodPost, path: path, body: data, contentType: contentType}
	if err := a.doJSON(ctx, accessToken, ar, &r); err != nil {
		return UploadedIcon{}, err
	}
	var icon struct {
		MediaID       string `json:"mediaId"`
		DisplayIconID string `json:"displayIconId"`
		New           bool   `json:"new"`
	}
	if err := json.Unmarshal(r.DisplayIcon, &icon); err != nil || icon.MediaID == "" {
		return UploadedIcon{}, errors.New("yoto POST /media/displayIcons/user/me/upload: no media ID in the answer")
	}
	return UploadedIcon{MediaID: icon.MediaID, DisplayIconID: icon.DisplayIconID, New: icon.New, Raw: r.DisplayIcon}, nil
}

// CreateCard creates a MYO card, or replaces the content of card.CardID if set, and returns
// the card's ID (POST /content, step 4).
func (a API) CreateCard(ctx context.Context, accessToken string, card Card) (string, error) {
	body, err := json.Marshal(card)
	if err != nil {
		return "", fmt.Errorf("yoto POST /content: encode: %w", err)
	}
	return a.SaveCardBody(ctx, accessToken, body)
}

// SaveCardBody posts a card body as it is: an edited own card keeps fields the builder does
// not set exactly as Yoto returned them. It returns the card's ID.
func (a API) SaveCardBody(ctx context.Context, accessToken string, body []byte) (string, error) {
	var r struct {
		CardID string `json:"cardId"`
		Card   struct {
			CardID string `json:"cardId"`
		} `json:"card"`
	}
	if err := a.doJSON(ctx, accessToken, apiRequest{method: http.MethodPost, path: "/content", body: body}, &r); err != nil {
		return "", err
	}
	if r.Card.CardID != "" {
		return r.Card.CardID, nil
	}
	if r.CardID != "" {
		return r.CardID, nil
	}
	return "", errors.New("yoto POST /content: no card ID in the answer")
}
