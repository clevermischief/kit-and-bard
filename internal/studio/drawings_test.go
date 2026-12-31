package studio

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/icons"
)

func (f *fakeStore) CreateDrawing(_ context.Context, now time.Time, d Drawing) (Drawing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.drawings == nil {
		f.drawings = map[int64]Drawing{}
	}
	f.nextDrawing++
	d.ID, d.Revision, d.UpdatedAt = f.nextDrawing, 1, now
	f.drawings[d.ID] = d
	return d, nil
}

func (f *fakeStore) Drawing(_ context.Context, id int64) (Drawing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.drawings[id]
	if !ok {
		return Drawing{}, ErrNotFound
	}
	return d, nil
}

func (f *fakeStore) Drawings(context.Context, int) ([]Drawing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var list []Drawing
	for _, d := range f.drawings {
		d.Doc = DrawingDoc{}
		list = append(list, d)
	}
	return list, nil
}

func (f *fakeStore) UpdateDrawing(_ context.Context, now time.Time, d Drawing) (Drawing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	old, ok := f.drawings[d.ID]
	switch {
	case !ok:
		return Drawing{}, ErrNotFound
	case old.Revision != d.Revision:
		return Drawing{}, ErrConflict
	}
	d.Revision++
	d.UpdatedAt = now
	f.drawings[d.ID] = d
	return d, nil
}

func (f *fakeStore) DeleteDrawing(_ context.Context, id, revision int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d, ok := f.drawings[id]; !ok || d.Revision != revision {
		return ErrConflict
	}
	delete(f.drawings, id)
	return nil
}

func (f *fakeStore) DrawingCount(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.drawings), nil
}

func testDrawing(name string) Drawing {
	px := bytes.Repeat([]byte{1, 2, 3, 255}, icons.Side*icons.Side)
	return Drawing{Name: name, Preview: px, Doc: DrawingDoc{Side: icons.Side, Layers: []DrawingLayer{{ID: "layer-1", Visible: true, Opacity: 1, Pixels: px}}}}
}

func TestDrawingsKeepAndCheck(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, store := newSaveService(t, nil, nil, &now)
	d, err := s.CreateDrawing(t.Context(), testDrawing("  Big  moon "))
	if err != nil || d.ID == 0 || d.Revision != 1 || d.Name != "Big moon" {
		t.Fatalf("created %+v, %v", d, err)
	}
	d.Name = "Moon"
	if d, err = s.UpdateDrawing(t.Context(), d); err != nil || d.Revision != 2 || store.drawings[d.ID].Name != "Moon" {
		t.Fatalf("updated %+v, %v", d, err)
	}
	stale := d
	stale.Revision = 1
	if _, err := s.UpdateDrawing(t.Context(), stale); !errors.Is(err, ErrConflict) {
		t.Errorf("stale update: %v", err)
	}
	bad := map[string]func(*Drawing){
		"no layers":      func(d *Drawing) { d.Doc.Layers = nil },
		"short pixels":   func(d *Drawing) { d.Doc.Layers[0].Pixels = d.Doc.Layers[0].Pixels[:8] },
		"other size":     func(d *Drawing) { d.Doc.Side = 20 },
		"active outside": func(d *Drawing) { d.Doc.Active = 1 },
		"opacity":        func(d *Drawing) { d.Doc.Layers[0].Opacity = 2 },
		"no layer id":    func(d *Drawing) { d.Doc.Layers[0].ID = "" },
		"short preview":  func(d *Drawing) { d.Preview = nil },
		"long name":      func(d *Drawing) { d.Name = strings.Repeat("x", 61) },
	}
	for name, spoil := range bad {
		d := testDrawing("x")
		spoil(&d)
		if _, err := s.CreateDrawing(t.Context(), d); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDrawingsAreBounded(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, store := newSaveService(t, nil, nil, &now)
	store.drawings = map[int64]Drawing{}
	for i := range MaxDrawings {
		store.drawings[int64(i+1)] = Drawing{ID: int64(i + 1)}
	}
	if _, err := s.CreateDrawing(t.Context(), testDrawing("one more")); !errors.Is(err, ErrDrawingsFull) {
		t.Errorf("full: %v", err)
	}
}
