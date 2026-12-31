package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

type ArtworkSource interface {
	Read(context.Context, string) ([]byte, string, error)
	Tile(context.Context, string) ([]byte, string, error) // a cover's dashboard copy
	Status() artwork.Status
	URL(string, string) string
	CoverURL(string, string) string
}
type ArtworkStatus struct {
	Registered  int64 `json:"registered"`
	Ready       int64 `json:"ready"`
	Failed      int64 `json:"failed"`
	Bytes       int64 `json:"bytes"`
	Indexing    bool  `json:"indexing"`
	CardsDone   int64 `json:"cards_done"`
	CardsTotal  int64 `json:"cards_total"`
	CardsFailed int64 `json:"cards_failed"`
}
type libraryPresentation interface {
	PresentCards([]yoto.LibraryCard) []yoto.LibraryCard
	PresentDetail(yoto.CardDetail) yoto.CardDetail
	WarmStatus() library.WarmStatus
}

func (a *accountHandlers) serveArtwork(w http.ResponseWriter, r *http.Request) {
	if a.opts.Artwork == nil {
		http.NotFound(w, r)
		return
	}
	a.sendArtwork(w, r, a.opts.Artwork.Read)
}

// serveTile answers a cover's tile; only the current recipe's name is served.
func (a *accountHandlers) serveTile(w http.ResponseWriter, r *http.Request) {
	if a.opts.Artwork == nil || r.PathValue("variant") != artwork.TileVariant {
		http.NotFound(w, r)
		return
	}
	a.sendArtwork(w, r, a.opts.Artwork.Tile)
}

func (a *accountHandlers) sendArtwork(w http.ResponseWriter, r *http.Request, read func(context.Context, string) ([]byte, string, error)) {
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	data, mediaType, err := read(ctx, r.PathValue("key"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(data)
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:])+`"`)
	http.ServeContent(w, r, "artwork", time.Time{}, bytes.NewReader(data))
}

func (a *accountHandlers) artworkStatus(w http.ResponseWriter, _ *http.Request) {
	status := ArtworkStatus{}
	if a.opts.Artwork != nil {
		cache := a.opts.Artwork.Status()
		status.Registered, status.Ready, status.Failed, status.Bytes = int64(cache.Registered), int64(cache.Ready), int64(cache.Failed), cache.Bytes
	}
	if source, ok := a.opts.Library.(libraryPresentation); ok {
		warm := source.WarmStatus()
		status.Indexing, status.CardsDone, status.CardsTotal, status.CardsFailed = warm.Indexing, int64(warm.CardsDone), int64(warm.CardsTotal), int64(warm.CardsFailed)
	}
	replyJSON(w, 200, status)
}

// coverURL is the address on this server of a cover's tile; "" when there is no
// cache or the address is not one it takes.
func (a *accountHandlers) coverURL(raw, version string) string {
	if a.opts.Artwork == nil || raw == "" {
		return ""
	}
	return a.opts.Artwork.CoverURL(raw, version)
}

func (a *accountHandlers) libraryView(ctx context.Context, snapshot library.Snapshot) LibraryView {
	cards := a.presentLibraryCards(ctx, snapshot.Cards)
	for i, held := range snapshot.Held {
		if held.RevealAt > 0 {
			snapshot.Held[i].RevealDate = time.UnixMilli(held.RevealAt).In(a.householdLocation()).Format(time.DateOnly)
		}
	}
	var policy *library.EmbargoPolicy
	if snapshot.EmbargoPolicy.Valid() {
		policy = &snapshot.EmbargoPolicy
	}
	positions := library.ShelfPositions(cards)
	for i := range cards {
		cards[i].ShelfPosition = positions[cards[i].ID]
	}
	return LibraryView{Status: "ready", Cards: cards, SyncedAt: snapshot.SyncedAt, QuarantineEnabled: snapshot.QuarantineEnabled, EmbargoPolicy: policy, Memberships: snapshot.Memberships, Quarantined: snapshot.Held, Additions: snapshot.Additions}
}

func (a *accountHandlers) presentLibraryCards(ctx context.Context, cards []yoto.LibraryCard) []yoto.LibraryCard {
	if p, ok := a.opts.Library.(libraryPresentation); ok {
		cards = p.PresentCards(cards)
	} else {
		cards = append([]yoto.LibraryCard{}, cards...)
	}
	return a.photoCovers(ctx, cards)
}
