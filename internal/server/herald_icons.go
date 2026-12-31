package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/yoto"
)

// Chapter icons through Herald: the 16 by 16 pictures the player shows, from the
// dashboard's own artwork cache, so a key never contacts Yoto. Like covers, the address
// carries the key's art pass instead of its secret, and only that key's cards' icons
// are served.

// chapterIcon is a chapter's own icon, else its first track's.
func chapterIcon(chapter yoto.CardChapter) string {
	if chapter.IconURL != "" || len(chapter.Tracks) == 0 {
		return chapter.IconURL
	}
	return chapter.Tracks[0].IconURL
}

// chapterArtwork is a chapter's icon in the artwork cache, as the dashboard shows it. Card
// details give Yoto's own icon addresses, which only the cache may fetch.
func (a *accountHandlers) chapterArtwork(chapter yoto.CardChapter) string {
	return a.artworkURL(chapterIcon(chapter), "")
}

// artworkKey is the cache key in a dashboard artwork address, or "".
func artworkKey(local string) string {
	key, ok := strings.CutPrefix(local, "/api/v1/artwork/")
	if !ok || key == "" || strings.Contains(key, "/") || strings.ContainsAny(key, "?#") {
		return ""
	}
	return key
}

func keyIcon(local, pass, card string) string {
	key := artworkKey(local)
	if key == "" {
		return ""
	}
	return heraldPrefix + "icon/" + pass + "/" + card + "/" + key
}

func (a *accountHandlers) heraldIconRoute(w http.ResponseWriter, r *http.Request) {
	heraldCORS(w, r)
	if !a.keysReady(w) || a.opts.Artwork == nil || a.opts.Inspector == nil {
		http.NotFound(w, r)
		return
	}
	address := clientIP(r)
	if !a.keyLimits.attemptAllowed(address, a.opts.Now()) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	j, err := a.opts.Keys.ArtAccess(ctx, r.PathValue("pass"))
	if err != nil {
		if errors.Is(err, apikey.ErrNotFound) {
			a.keyLimits.failed(address, a.opts.Now())
		}
		http.NotFound(w, r)
		return
	}
	if !a.keyCardIcon(ctx, j, r.PathValue("card"), r.PathValue("key")) {
		http.NotFound(w, r)
		return
	}
	a.sendArtwork(w, r, a.opts.Artwork.Read)
}

// keyCardIcon reports whether key is a chapter icon of one of the key's cards.
func (a *accountHandlers) keyCardIcon(ctx context.Context, j apikey.Key, card, key string) bool {
	if _, ok, err := a.keyCard(ctx, j, card); err != nil || !ok {
		return false
	}
	detail, err := a.opts.Inspector.Detail(ctx, card)
	if err != nil {
		return false
	}
	for _, chapter := range detail.Chapters {
		if artworkKey(a.chapterArtwork(chapter)) == key {
			return true
		}
	}
	return false
}
