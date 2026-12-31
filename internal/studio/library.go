package studio

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
)

// LibraryCard is one of the household's own MYO cards with its tracks in card order.
// Cards shared with the household are never listed.
type LibraryCard struct {
	RevisionCount, ChangedAt            int64
	HasDraft, ExternalChanges, Archived bool
	ID                                  string
	Title                               string
	CoverURL                            string // the card's cover on Yoto's image server, or ""
	UpdatedAt                           time.Time
	MadeHere                            bool
	Editable                            bool // false for a card that follows a podcast feed
	Undo                                bool // a body from before the last update is kept
	Tracks                              []LibraryTrack
}

// LibraryTrack is one track of a library card. Audio is set for uploaded audio and
// StreamURL for a stream; neither is set for a track the builder cannot use again, such as
// one without a transcoded format.
type LibraryTrack struct {
	Chapter      int // 0-based chapter position; several tracks may share one
	ChapterKey   string
	ChapterTitle string
	Label        string // the chapter's player label
	TrackKey     string
	Title        string
	Audio        *builder.AudioRef
	StreamURL    string
	Icon         string // "yoto:#<mediaId>", or ""
	IconURL      string // where the icon's image is, or ""
}

// IndexedCard is one own card as read from Yoto: what the library shows, with the
// change time Yoto reported and the body exactly as read.
type IndexedCard struct {
	ID        string
	Title     string
	CoverURL  string
	UpdatedAt time.Time
	Editable  bool
	Tracks    []LibraryTrack
	Body      []byte
}

// LibraryStore keeps the index of the household's own cards.
type LibraryStore interface {
	OwnIconPlacements(ctx context.Context) ([]icons.Icon, error)
	CardVersions(ctx context.Context) (map[string]time.Time, error)
	SaveIndexedCard(ctx context.Context, now time.Time, card IndexedCard) error
	ForgetCard(ctx context.Context, cardID string) error
	LibraryCards(ctx context.Context) ([]LibraryCard, error)
}

// maxLibraryTracks bounds what one library answer carries.
const maxLibraryTracks = 20000

// Library lists the household's own cards with their tracks in card order. Asking also
// starts a read of the cards when the last one is old.
func (s *Service) Library(ctx context.Context) ([]LibraryCard, error) {
	s.RefreshIndex(false)
	cards, err := s.opts.Store.LibraryCards(ctx)
	if err != nil {
		return nil, err
	}
	total := 0
	for i := range cards {
		if total+len(cards[i].Tracks) > maxLibraryTracks {
			return cards[:i], nil
		}
		total += len(cards[i].Tracks)
	}
	return cards, nil
}

// Playable turns an own card's uploaded tracks into addresses the parent's browser can
// play. The addresses are signed by Yoto and are never stored or logged.
type Playable interface {
	PlayableTracks(ctx context.Context, cardID string) (map[[2]string]string, error)
}

const (
	listenFor   = time.Hour // a card's playable addresses are used again for this long
	maxListened = 64        // cards whose addresses are held at once
)

type listenEntry struct {
	urls    map[[2]string]string
	fetched time.Time
}

// ErrNoListen means the service was built without a way to play cards.
var ErrNoListen = errors.New("listening unavailable")

// ListenURL is a playable address for one track of one of the household's own cards, for
// Listen on the parent's device. A card's addresses are read once and held in memory for
// an hour; they are signed for longer than that.
func (s *Service) ListenURL(ctx context.Context, cardID, chapterKey, trackKey string) (string, error) {
	if s.opts.Playable == nil {
		return "", ErrNoListen
	}
	known, err := s.opts.Store.CardVersions(ctx)
	if err != nil {
		return "", err
	}
	if _, own := known[cardID]; !own {
		return "", ErrNotFound // only the household's own cards
	}
	now := s.opts.Now()
	s.mu.Lock()
	entry, ok := s.listened[cardID]
	s.mu.Unlock()
	if !ok || now.Sub(entry.fetched) > listenFor {
		urls, err := s.opts.Playable.PlayableTracks(ctx, cardID)
		if err != nil {
			return "", err
		}
		entry = listenEntry{urls: urls, fetched: now}
		s.mu.Lock()
		if len(s.listened) >= maxListened {
			clear(s.listened)
		}
		s.listened[cardID] = entry
		s.mu.Unlock()
	}
	url := entry.urls[[2]string{chapterKey, trackKey}]
	if url == "" {
		return "", ErrNotFound
	}
	return url, nil
}

// maxListenCards bounds the cards asked about for one Listen by reference.
const maxListenCards = 3

// ListenAudio is a playable address for audio by its reference, when one of the household's
// own cards has it, so a draft's chapter can be heard. Yoto gives an address only
// for a card's track: audio that is on no card yet answers ErrNotFound.
func (s *Service) ListenAudio(ctx context.Context, sha256 string) (string, error) {
	if s.opts.Playable == nil {
		return "", ErrNoListen
	}
	cards, err := s.opts.Store.LibraryCards(ctx)
	if err != nil {
		return "", err
	}
	asked := 0
	for _, card := range cards {
		for _, t := range card.Tracks {
			if t.Audio == nil || t.Audio.SHA256 != sha256 {
				continue
			}
			url, err := s.ListenURL(ctx, card.ID, t.ChapterKey, t.TrackKey)
			if !errors.Is(err, ErrNotFound) {
				return url, err
			}
			if asked++; asked >= maxListenCards {
				return "", ErrNotFound
			}
			break // this card no longer plays it: another may
		}
	}
	return "", ErrNotFound
}
