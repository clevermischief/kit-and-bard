package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"
	"unicode/utf8"

	"kitandbard/internal/icons"
)

// Pixel Lab drawings kept in the Studio store, so a parent can come back to an icon
// in another session or on another device. A drawing is not an icon in the account until
// it is saved there. A moving icon is kept too, as its GIF.

// ErrDrawingsFull means the store holds MaxDrawings already.
var ErrDrawingsFull = errors.New("too many drawings")

const (
	MaxDrawings     = 500
	MaxLayers       = 16 // one in Community 1.0; the 1.1 layer stack adds more
	maxLayerID      = 40
	maxDrawingBytes = 60000 // a still drawing's stored JSON

	DrawingStill  = "still"  // layers
	DrawingMoving = "moving" // a 16×16 GIF, made from an animated picture
)

// Drawing is one saved drawing. Preview is the flattened picture, Side×Side RGBA, which the
// browser works out, so the server never composites layers itself; for a moving drawing it is
// the GIF's first frame, read here.
type Drawing struct {
	ID        int64
	Revision  int64
	Name      string
	Kind      string // DrawingStill or DrawingMoving; "" is still
	Doc       DrawingDoc
	Preview   []byte
	UpdatedAt time.Time
}

// DrawingDoc is the drawing as Pixel Lab keeps it: layers of Side×Side non-premultiplied
// RGBA, or for a moving drawing only its GIF. Bytes are base64 in JSON.
type DrawingDoc struct {
	Side   int            `json:"side"`
	Active int            `json:"active"`
	Layers []DrawingLayer `json:"layers,omitempty"`
	GIF    []byte         `json:"gif,omitempty"`
}

type DrawingLayer struct {
	ID      string  `json:"id"`
	Visible bool    `json:"visible"`
	Opacity float64 `json:"opacity"`
	Pixels  []byte  `json:"pixels"`
}

// DrawingStore keeps drawings under revision checks, like drafts: ErrNotFound for a missing
// drawing and ErrConflict for a changed one.
type DrawingStore interface {
	DrawingReader
	CreateDrawing(ctx context.Context, now time.Time, d Drawing) (Drawing, error)
	UpdateDrawing(ctx context.Context, now time.Time, d Drawing) (Drawing, error)
	DeleteDrawing(ctx context.Context, id, revision int64) error
}

type DrawingReader interface {
	Drawing(ctx context.Context, id int64) (Drawing, error)
	Drawings(ctx context.Context, limit int) ([]Drawing, error) // without Doc, newest first
	DrawingCount(ctx context.Context) (int, error)
}

// Drawings lists saved drawings, newest first, without their layers.
func (s *Service) Drawings(ctx context.Context) ([]Drawing, error) {
	return s.opts.Store.Drawings(ctx, MaxDrawings)
}

func (s *Service) Drawing(ctx context.Context, id int64) (Drawing, error) {
	return s.opts.Store.Drawing(ctx, id)
}

// CreateDrawing saves a new drawing.
func (s *Service) CreateDrawing(ctx context.Context, d Drawing) (Drawing, error) {
	if err := checkDrawing(&d); err != nil {
		return Drawing{}, err
	}
	n, err := s.opts.Store.DrawingCount(ctx)
	if err != nil {
		return Drawing{}, err
	}
	if n >= MaxDrawings {
		return Drawing{}, ErrDrawingsFull
	}
	return s.opts.Store.CreateDrawing(ctx, s.opts.Now(), d)
}

// UpdateDrawing replaces a drawing if d.Revision is still the stored one.
func (s *Service) UpdateDrawing(ctx context.Context, d Drawing) (Drawing, error) {
	if err := checkDrawing(&d); err != nil {
		return Drawing{}, err
	}
	return s.opts.Store.UpdateDrawing(ctx, s.opts.Now(), d)
}

func (s *Service) DeleteDrawing(ctx context.Context, id, revision int64) error {
	return s.opts.Store.DeleteDrawing(ctx, id, revision)
}

// checkDrawing tidies the name and refuses a drawing Pixel Lab could not have made.
func checkDrawing(d *Drawing) error {
	name, ok := iconName(d.Name)
	if !ok {
		return ErrInvalid
	}
	d.Name = name
	switch d.Kind {
	case "", DrawingStill:
		d.Kind = DrawingStill
		return checkStill(d)
	case DrawingMoving:
		return checkMoving(d)
	}
	return ErrInvalid
}

// checkMoving takes a moving drawing's first frame from its GIF as the preview.
func checkMoving(d *Drawing) error {
	if d.Doc.Side != icons.Side || d.Doc.Active != 0 || len(d.Doc.Layers) != 0 || len(d.Doc.GIF) > icons.MaxGIFBytes ||
		!bytes.HasPrefix(d.Doc.GIF, []byte("GIF8")) {
		return ErrInvalid
	}
	p, err := icons.Fingerprint(d.Doc.GIF)
	if err != nil || p.Width != icons.Side || p.Height != icons.Side {
		return ErrInvalid
	}
	d.Preview = p.First
	return nil
}

func checkStill(d *Drawing) error {
	doc := d.Doc
	if doc.Side != icons.Side || len(doc.Layers) < 1 || len(doc.Layers) > MaxLayers || len(doc.GIF) != 0 ||
		doc.Active < 0 || doc.Active >= len(doc.Layers) || len(d.Preview) != doc.Side*doc.Side*4 {
		return ErrInvalid
	}
	for _, l := range doc.Layers {
		if !validLayer(l, doc.Side) {
			return ErrInvalid
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil || len(raw) > maxDrawingBytes {
		return ErrInvalid
	}
	return nil
}

func validLayer(l DrawingLayer, side int) bool {
	return l.ID != "" && len(l.ID) <= maxLayerID && utf8.ValidString(l.ID) && len(l.Pixels) == side*side*4 &&
		!math.IsNaN(l.Opacity) && l.Opacity >= 0 && l.Opacity <= 1
}
