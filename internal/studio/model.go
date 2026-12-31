// Package studio runs the MYO builder on top of the pure builder core: it keeps
// drafts, follows each upload until Yoto has transcoded it, remembers the household's
// audio references for reuse and makes the cards. No audio the parent picks passes
// through it: the browser uploads straight to Yoto and only the returned reference is
// kept. The one exception is a connected service's title (see copy.go): the server holds
// each piece in a spool file only until Yoto has transcoded it.
package studio

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/streams"
	"kitandbard/internal/yoto"
)

// MaxItems bounds a draft, several cards included.
const MaxItems = 500

// maxDraftBytes matches the Studio store's limit on a draft body.
const maxDraftBytes = 262144

var (
	ErrDraftFull = errors.New("draft storage is full")
	ErrNotFound  = errors.New("draft not found")
	ErrConflict  = errors.New("draft changed")
	ErrInvalid   = errors.New("invalid request")
	ErrBusy      = errors.New("too many uploads in progress")
)

// Body is what a draft stores: the parent's draft and the cards already made from it,
// one per planned card in order. Making the cards again replaces their content.
type Body struct {
	builder.Draft
	Cards       []string          `json:"cards,omitempty"`
	PartDigests map[string]string `json:"part_digests,omitempty"`
	Edit        *Edit             `json:"edit,omitempty"` // set when the draft edits a published card
	// AddFailed says why the server could not add the card by itself, until the
	// parent saves the draft again. Only the service writes it.
	AddFailed string `json:"add_failed,omitempty"`
}

// Edit names the published card a draft edits, with the change time Yoto reported when it
// was opened. Saving refuses if Yoto's card has changed since.
type Edit struct {
	Digest    string `json:"digest,omitempty"`
	CardID    string `json:"card_id"`
	UpdatedAt int64  `json:"updated_at"` // Unix ms; 0 when Yoto gave none
	// Cover is the kept cover the card has now, as a draft names it, or "".
	Cover string `json:"cover,omitempty"`
	// CoverURL is the card's cover on Yoto's image server when the draft was opened, for the
	// list of drafts, or "".
	CoverURL string `json:"cover_url,omitempty"`
}

// Draft is one saved draft. Revision guards every change.
type Draft struct {
	ID        int64
	Revision  int64
	UpdatedAt time.Time
	Body      Body
}

// Audio is a reusable transcoded upload or a track of one of the household's own cards.
type Audio struct {
	builder.AudioRef
	Title      string
	Source     string // "upload" or "card"
	SourceCard string
	AddedAt    time.Time
}

// Store keeps drafts, reusable audio, the cards made here and the library of the
// household's own cards in the Studio store.
type Store interface {
	DraftStore
	ReuseStore
	LibraryStore
	EditStore
	PixelStore
}

// PixelStore keeps the icon catalogue, Pixel Lab's drawings and the covers made here.
type PixelStore interface {
	IconStore
	DrawingStore
	CoverStore
}

// EditStore finds the draft editing a card and keeps each card's earlier bodies for undo.
type EditStore interface {
	HistoryStore
	DraftForCard(ctx context.Context, cardID string) (Draft, bool, error)
}

// DraftStore keeps drafts under revision checks.
type DraftStore interface {
	CreateDraft(ctx context.Context, now time.Time, body Body) (Draft, error)
	Draft(ctx context.Context, id int64) (Draft, error)
	Drafts(ctx context.Context, limit int) ([]Draft, error)
	UpdateDraft(ctx context.Context, now time.Time, d Draft) (Draft, error) // ErrConflict, ErrNotFound
	DeleteDraft(ctx context.Context, id, revision int64) error              // ErrConflict, ErrNotFound
}

// ReuseStore keeps the audio uploaded here and the cards made here.
type ReuseStore interface {
	CopyStore
	MadeStore
	SaveAudio(ctx context.Context, a Audio) error
	Audio(ctx context.Context, limit int) ([]Audio, error)
	SaveCard(ctx context.Context, now time.Time, cardID, title string, body []byte) error
}

// Yoto is the Studio grant's side of the transcode pipeline, card creation and the read of
// the household's own cards.
type Yoto interface {
	UploadSlot(ctx context.Context) (yoto.UploadSlot, error)
	Transcoded(ctx context.Context, uploadID string, loudnorm bool) (yoto.Transcode, bool, error)
	CreateCard(ctx context.Context, card yoto.Card) (string, error)
	OwnCards(ctx context.Context) ([]yoto.OwnCard, error)
	OwnCardContent(ctx context.Context, id string) (yoto.OwnCardBody, error)
}

// StreamChecker checks a stream address as the player would fetch it.
type StreamChecker interface {
	Check(ctx context.Context, raw string, fresh bool) streams.Checked
}
