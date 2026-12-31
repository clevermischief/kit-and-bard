package yoto

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// TrackSource holds the addresses a card gives one track (or, under an empty
// track key, its chapter). They can carry private tokens: server-side only.
type TrackSource struct {
	Stream  bool
	URL     string
	Format  string
	IconURL string
	// Audio is an uploaded track's reference, the hash of "yoto:#<hash>", or "".
	Audio string
}

// CardSources maps {chapter, track} and {chapter, ""} keys to their addresses.
type CardSources map[[2]string]TrackSource

// WebAddress accepts an absolute http(s) URL with a host and no control
// characters, up to 4 KiB. Private and home-network hosts are allowed.
func WebAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 || strings.ContainsFunc(raw, unicode.IsControl) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return ""
	}
	return u.String()
}

// ParseCardSources reads stream and web-icon addresses from a saved /card body.
func ParseCardSources(raw json.RawMessage) (CardSources, error) {
	var body struct {
		Card *struct {
			Content *struct {
				Chapters []detailNode `json:"chapters"`
			} `json:"content"`
		} `json:"card"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Card == nil {
		return nil, errors.New("invalid card source")
	}
	sources := CardSources{}
	if body.Card.Content == nil {
		return sources, nil
	}
	if len(body.Card.Content.Chapters) > 1000 {
		return nil, errors.New("too many chapters")
	}
	for _, chapter := range body.Card.Content.Chapters {
		addChapterSources(sources, chapter)
	}
	return sources, nil
}

func addChapterSources(sources CardSources, chapter detailNode) {
	key := safeDetailKey(chapter.Key)
	if key == "" || len(chapter.Tracks) > 1000 {
		return
	}
	own := TrackSource{IconURL: WebAddress(chapter.Display.IconURL)}
	hasIcon := own.IconURL != "" || detailIcon(chapter.Display.Icon) != ""
	for _, track := range chapter.Tracks {
		trackKey := safeDetailKey(track.Key)
		if trackKey == "" {
			continue
		}
		source := TrackSource{IconURL: WebAddress(track.Display.IconURL), Format: detailFormat(track.Format)}
		if track.Type == "stream" {
			source.Stream, source.URL = true, WebAddress(track.TrackURL)
		} else {
			source.Audio = audioReference(track.TrackURL)
		}
		sources[[2]string{key, trackKey}] = source
		// A chapter without an icon shows its first track's, as card details do.
		if !hasIcon {
			own.IconURL, hasIcon = source.IconURL, source.IconURL != "" || detailIcon(track.Display.Icon) != ""
		}
	}
	sources[[2]string{key, ""}] = own
}

// IconURL is the web-address icon for a track, or for its chapter when track
// is empty. A web icon wins over a pixel icon on the same item (observed
// observation); a track's own icon wins over its chapter's.
func (c CardSources) IconURL(chapter, track string) string {
	if track != "" {
		if source := c[[2]string{chapter, track}]; source.IconURL != "" {
			return source.IconURL
		}
	}
	return c[[2]string{chapter, ""}].IconURL
}

// audioReference is the hash of an uploaded track's "yoto:#<hash>" address, or "".
func audioReference(raw string) string {
	hash, ok := strings.CutPrefix(raw, "yoto:#")
	if !ok || !ValidAudioHash(hash) {
		return ""
	}
	return hash
}

// ValidAudioHash accepts the hash Yoto gives a transcoded upload, as it writes it after
// "yoto:#": base64url, 43 characters for a SHA-256, so up to 128 of A-Z a-z 0-9 - _.
// It is not hexadecimal.
func ValidAudioHash(hash string) bool {
	if hash == "" || len(hash) > 128 {
		return false
	}
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}
