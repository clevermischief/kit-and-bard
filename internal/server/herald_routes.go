package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/artwork"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

// The Herald API is the one API other home services use, with an API key; the
// jukebox page is built on it too. It lives outside /api/v1, so the dashboard's
// session and admin checks never apply and no dashboard route is reachable with a key. It
// takes the key only as a Bearer header and sets no cookies. Every route names the
// permission it needs.
const (
	heraldPrefix      = "/api/herald/v1/"
	jukeboxPagePrefix = "/jukebox/"
)

type keyHandler func(http.ResponseWriter, *http.Request, apikey.Key)

// heraldRoute is one Herald route: its method and path below the prefix.
type heraldRoute struct {
	method, path string
	handler      http.HandlerFunc
}

// heraldRoutes is the whole Herald API, in one table so a test can hold the published
// reference to it.
func (a *accountHandlers) heraldRoutes() []heraldRoute {
	return []heraldRoute{
		{"GET", "/key", a.keyAuth("", a.heraldKeyRoute)},
		{"GET", "/players", a.keyAuth(apikey.PermPlayersRead, a.heraldPlayersRoute)},
		{"GET", "/players/{id}", a.keyAuth(apikey.PermPlayersRead, a.heraldPlayerRoute)},
		{"GET", "/cards", a.keyAuth(apikey.PermCardsRead, a.heraldCardsRoute)},
		{"GET", "/cards/popular", a.keyAuth(apikey.PermCardsRead, a.heraldPopularRoute)},
		{"GET", "/cards/{id}", a.keyAuth(apikey.PermCardsRead, a.heraldCardRoute)},
		{"GET", "/people", a.keyAuth(apikey.PermPeopleRead, a.heraldPeopleRoute)},
		{"GET", "/art/{pass}/{key}", a.heraldArtRoute},
		{"GET", "/icon/{pass}/{card}/{key}", a.heraldIconRoute},
		{"GET", "/events", a.keyAuth(heraldEventsPermission, a.heraldEvents)},
		{"POST", "/players/{id}/commands", a.keyAuth("", a.heraldCommand)},
		{"GET", "/jukebox/state", a.keyAuth(apikey.PermPageJukebox, a.jukeboxStateRoute)},
		{"GET", "/speakers", a.keyAuth(apikey.PermPlayersRead, a.speakersRoute)},
		{"POST", "/speakers/{id}/play", a.keyAuth("", a.speakerPlayRoute)},
		{"POST", "/speakers/{id}/stop", a.keyAuth("", a.speakerStopRoute)},
		{"GET", "/players/{id}/battery", a.keyAuth(apikey.PermBatteryRead, a.heraldBattery)},
		{"POST", "/players/pause-all", a.keyAuth(apikey.PermPauseAll, a.heraldPauseAll)},
		{"GET", "/routines/today", a.keyAuth(apikey.PermRoutinesRead, a.heraldRoutinesToday)},
		{"POST", "/routines/{id}/run", a.keyAuth(apikey.PermRoutinesRun, a.heraldRoutineRun(false))},
		{"POST", "/routines/{id}/skip", a.keyAuth(apikey.PermRoutinesRun, a.heraldRoutineRun(true))},
	}
}

func (a *accountHandlers) mountHerald(mux *http.ServeMux) {
	mux.HandleFunc("GET /jukebox/{secret}", a.jukeboxPageRoute)
	mux.HandleFunc("OPTIONS /api/herald/v1/{path...}", a.heraldPreflight)
	for _, route := range a.heraldRoutes() {
		mux.HandleFunc(route.method+" "+strings.TrimSuffix(heraldPrefix, "/")+route.path, route.handler)
	}
}

// heraldPreflight answers a browser's CORS preflight. It cannot see the secret, so it
// admits any origin; the real request then checks the key's dashboard addresses.
func (a *accountHandlers) heraldPreflight(w http.ResponseWriter, r *http.Request) {
	heraldCORS(w, r)
	h := w.Header()
	h.Set("Access-Control-Allow-Methods", "GET, POST")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Last-Event-ID")
	h.Set("Access-Control-Max-Age", "600")
	if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
		h.Set("Access-Control-Allow-Private-Network", "true")
	}
	w.WriteHeader(http.StatusNoContent)
}

func heraldCORS(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Origin")
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
	}
}

// keyAuth admits a request that carries a current API key holding the permission (none
// named: any key), from an allowed browser origin, and throttles addresses that keep
// presenting wrong keys.
func (a *accountHandlers) keyAuth(permission string, next keyHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		heraldCORS(w, r)
		if !a.keysReady(w) {
			return
		}
		address := clientIP(r)
		if !a.keyLimits.attemptAllowed(address, a.opts.Now()) {
			w.Header().Set("Retry-After", "60")
			apiError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		j, err := a.opts.Keys.Authenticate(r.Context(), bearerSecret(r), address)
		if errors.Is(err, apikey.ErrExpired) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="kitandbard", error="invalid_token"`)
			apiError(w, http.StatusUnauthorized, "key_expired")
			return
		}
		if errors.Is(err, apikey.ErrNotFound) {
			a.keyLimits.failed(address, a.opts.Now())
			w.Header().Set("WWW-Authenticate", `Bearer realm="kitandbard"`)
			apiError(w, http.StatusUnauthorized, "key_not_found")
			return
		}
		if err != nil {
			apiError(w, http.StatusServiceUnavailable, "keys_unavailable")
			return
		}
		if permission != "" && !j.Allows(permission) {
			apiError(w, http.StatusForbidden, "permission_missing")
			return
		}
		if !a.originAllowed(r, j) {
			w.Header().Del("Access-Control-Allow-Origin")
			apiError(w, http.StatusForbidden, "origin_not_allowed")
			return
		}
		next(w, r.WithContext(commandlog.WithSource(r.Context(), keySource(j, address, "herald"))), j)
	}
}

// keySource is how the command log names a key's commands: a jukebox, or another key, by
// its name, with the client's address.
func keySource(j apikey.Key, address, via string) commandlog.CommandSource {
	kind := commandlog.KindKey
	if j.IsJukebox() {
		kind = commandlog.KindJukebox
	}
	return commandlog.CommandSource{Kind: kind, ID: j.ID, Name: j.Name, Via: via, ClientIP: address}
}

func bearerSecret(r *http.Request) string {
	value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

func remoteAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// originAllowed admits requests without an Origin (not from a browser page), from this
// server's own pages (including configured proxied HTTPS origins), or from a listed
// dashboard address; an empty list admits any.
func (a *accountHandlers) originAllowed(r *http.Request, j apikey.Key) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || len(j.Origins) == 0 || slices.Contains(j.Origins, strings.ToLower(origin)) {
		return true
	}
	if a.sameOrigin != nil && a.sameOrigin(r, origin) {
		return true
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(origin, scheme+"://"+r.Host)
}

func (a *accountHandlers) householdLocation() *time.Location {
	if located, ok := a.opts.Zone.(interface{ Location() *time.Location }); ok {
		return located.Location()
	}
	return time.UTC
}

// keyCards is the key's cards with local covers: its own list in order, or the
// whole library without archived cards. Cards no longer in the library are left out.
func (a *accountHandlers) keyCards(ctx context.Context, j apikey.Key) ([]yoto.LibraryCard, error) {
	if a.opts.Library == nil {
		return nil, errors.New("library unavailable")
	}
	if status, err := a.opts.Vault.Inspect(ctx); err != nil || (status != "ok" && status != "refreshing") {
		return []yoto.LibraryCard{}, nil
	}
	snapshot, err := a.opts.Library.Current(ctx)
	if err != nil {
		return nil, err
	}
	cards := withoutEmbargoed(a.presentLibraryCards(ctx, snapshot.Cards), snapshot, a.giftHidden)
	if !j.AllCards {
		byID := make(map[string]yoto.LibraryCard, len(cards))
		for _, card := range cards {
			byID[card.ID] = card
		}
		out := make([]yoto.LibraryCard, 0, len(j.Cards))
		for _, id := range j.Cards {
			if card, ok := byID[id]; ok {
				out = append(out, card)
			}
		}
		return out, nil
	}
	archived, err := a.archivedCards(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(cards, func(card yoto.LibraryCard) bool { return archived[card.ID] }), nil
}

// giftHidden is the library's own check for a card held back by an embargo.
func (a *accountHandlers) giftHidden(id string) bool {
	source, ok := a.opts.Library.(interface{ GiftHidden(string) bool })
	return ok && id != "" && source.GiftHidden(id)
}

// withoutEmbargoed drops held cards. The library already leaves them out; the key checks
// again because its screen is the child's, and a surprise shown early cannot be taken back.
// A card on a parent's list waits there until its embargo ends.
func withoutEmbargoed(cards []yoto.LibraryCard, snapshot library.Snapshot, hidden func(string) bool) []yoto.LibraryCard {
	held := make(map[string]bool, len(snapshot.Held))
	if snapshot.QuarantineEnabled {
		for _, card := range snapshot.Held {
			held[card.Gift.ID] = true
		}
	}
	return slices.DeleteFunc(cards, func(card yoto.LibraryCard) bool { return held[card.ID] || hidden(card.ID) })
}

func (a *accountHandlers) archivedCards(ctx context.Context) (map[string]bool, error) {
	archived := map[string]bool{}
	source, ok := a.opts.Library.(annotationSource)
	if !ok {
		return archived, nil
	}
	annotations, err := source.Annotations(ctx)
	if err != nil {
		return nil, err
	}
	for _, card := range annotations.Cards {
		if card.Visibility == "archived" {
			archived[card.CardID] = true
		}
	}
	return archived, nil
}

// keyCard returns one of the key's cards, or false.
func (a *accountHandlers) keyCard(ctx context.Context, j apikey.Key, id string) (yoto.LibraryCard, bool, error) {
	cards, err := a.keyCards(ctx, j)
	if err != nil {
		return yoto.LibraryCard{}, false, err
	}
	for _, card := range cards {
		if card.ID == id {
			return card, true, nil
		}
	}
	return yoto.LibraryCard{}, false, nil
}

// HeraldChapter is one chapter a key can start.
type HeraldChapter struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Label string `json:"label"`
	// Icon is the chapter's pixel icon through the key, or "" when it has none
	// kept here.
	Icon string `json:"icon"`
}

// HeraldCardDetail lists a card's chapters.
type HeraldCardDetail struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Cover    string          `json:"cover"`
	Chapters []HeraldChapter `json:"chapters"`
}

func (a *accountHandlers) heraldCardRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	card, ok, err := a.keyCard(ctx, j, r.PathValue("id"))
	if err != nil || a.opts.Inspector == nil {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	if !ok {
		apiError(w, http.StatusNotFound, "card_not_allowed")
		return
	}
	detail, err := a.opts.Inspector.Detail(ctx, card.ID)
	if err != nil {
		cardDetailError(w, err)
		return
	}
	out := HeraldCardDetail{ID: card.ID, Title: card.Title, Cover: keyCover(card.CoverURL, j.ArtPass()), Chapters: []HeraldChapter{}}
	for _, chapter := range detail.Chapters {
		if len(chapter.Tracks) > 0 {
			out.Chapters = append(out.Chapters, HeraldChapter{Key: chapter.Key, Title: chapter.Title, Label: chapter.Label,
				Icon: keyIcon(a.chapterArtwork(chapter), j.ArtPass(), card.ID)})
		}
	}
	replyJSON(w, http.StatusOK, out)
}

// heraldArtRoute serves a cover tile, by the key's art pass, only when it belongs to
// one of the key's cards. Wrong passes count against the address like wrong secrets.
func (a *accountHandlers) heraldArtRoute(w http.ResponseWriter, r *http.Request) {
	if a.opts.Artwork == nil || a.opts.Keys == nil {
		http.NotFound(w, r)
		return
	}
	address := clientIP(r)
	if !a.keyLimits.attemptAllowed(address, a.opts.Now()) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	j, err := a.opts.Keys.ArtAccess(ctx, r.PathValue("pass"))
	if err != nil {
		if errors.Is(err, apikey.ErrNotFound) {
			a.keyLimits.failed(address, a.opts.Now())
		}
		http.NotFound(w, r)
		return
	}
	cards, err := a.keyCards(ctx, j)
	pass := j.ArtPass()
	if key, ok := strings.CutPrefix(r.PathValue("key"), "photo-"); ok {
		if err != nil || !slices.ContainsFunc(cards, func(c yoto.LibraryCard) bool { return c.CoverURL == photoPrefix+key }) {
			http.NotFound(w, r)
			return
		}
		a.sendCardPhoto(w, r, key)
		return
	}
	want := keyCover("/api/v1/artwork/"+r.PathValue("key")+"/"+artwork.TileVariant, pass)
	ours := func(card yoto.LibraryCard) bool { return keyCover(card.CoverURL, pass) == want }
	if err != nil || want == "" || !slices.ContainsFunc(cards, ours) {
		http.NotFound(w, r)
		return
	}
	a.sendArtwork(w, r, a.opts.Artwork.Tile)
}
