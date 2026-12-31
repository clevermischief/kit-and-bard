package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/studio"
)

var testDrawingPixels = bytes.Repeat([]byte{5, 6, 7, 255}, 256)

func fakeDrawing(id, revision int64) studio.Drawing {
	return studio.Drawing{ID: id, Revision: revision, Name: "Moon", Preview: testDrawingPixels, UpdatedAt: time.UnixMilli(9),
		Doc: studio.DrawingDoc{Side: 16, Layers: []studio.DrawingLayer{{ID: "layer-1", Visible: true, Opacity: 1, Pixels: testDrawingPixels}}}}
}

func (f *fakeBuilder) Drawings(context.Context) ([]studio.Drawing, error) {
	d := fakeDrawing(3, 2)
	d.Doc = studio.DrawingDoc{}
	return []studio.Drawing{d}, f.err
}

func (f *fakeBuilder) Drawing(_ context.Context, id int64) (studio.Drawing, error) {
	if id != 3 {
		return studio.Drawing{}, studio.ErrNotFound
	}
	return fakeDrawing(3, 2), nil
}

func (f *fakeBuilder) CreateDrawing(_ context.Context, d studio.Drawing) (studio.Drawing, error) {
	if d.Kind == studio.DrawingMoving && string(d.Doc.GIF) == "GIF89a moving" && len(d.Doc.Layers) == 0 {
		d.ID, d.Revision, d.Preview = 5, 1, testDrawingPixels
		return d, nil
	}
	if len(d.Preview) != 1024 || len(d.Doc.Layers) != 1 || len(d.Doc.Layers[0].Pixels) != 1024 {
		return studio.Drawing{}, studio.ErrInvalid
	}
	d.ID, d.Revision = 4, 1
	return d, nil
}

func (f *fakeBuilder) UpdateDrawing(_ context.Context, d studio.Drawing) (studio.Drawing, error) {
	if d.Revision != 2 {
		return studio.Drawing{}, studio.ErrConflict
	}
	d.Revision = 3
	return d, nil
}

func (f *fakeBuilder) DeleteDrawing(_ context.Context, id, revision int64) error {
	if id != 3 || revision != 2 {
		return studio.ErrConflict
	}
	return nil
}

func drawingBody(revision int64, pixels string) string {
	b, _ := json.Marshal(BuilderDrawingInput{Revision: revision, Name: "Moon", Side: 16, Preview: base64.StdEncoding.EncodeToString(testDrawingPixels),
		Layers: []BuilderDrawingLayer{{ID: "layer-1", Visible: true, Opacity: 1, Pixels: pixels}}})
	return string(b)
}

func TestBuilderDrawingRoutes(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	pixels := base64.StdEncoding.EncodeToString(testDrawingPixels)
	w := f.request(t, "GET", "/api/v1/builder/drawings", "")
	var list BuilderDrawingList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Drawings) != 1 || list.Max != studio.MaxDrawings ||
		!strings.HasPrefix(list.Drawings[0].Preview, "data:image/png;base64,") {
		t.Fatalf("list %d %s", w.Code, w.Body)
	}
	w = f.request(t, "GET", "/api/v1/builder/drawings/3", "")
	var one BuilderDrawing
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &one) != nil || one.Revision != 2 || len(one.Layers) != 1 || one.Layers[0].Pixels != pixels {
		t.Fatalf("get %d %s", w.Code, w.Body)
	}
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/api/v1/builder/drawings/9", "", 404},
		{"GET", "/api/v1/builder/drawings/x", "", 404},
		{"POST", "/api/v1/builder/drawings", drawingBody(0, pixels), 201},
		{"POST", "/api/v1/builder/drawings", drawingBody(0, "not base64!"), 400},
		{"PUT", "/api/v1/builder/drawings/3", drawingBody(2, pixels), 200},
		{"PUT", "/api/v1/builder/drawings/3", drawingBody(1, pixels), 409},
		{"DELETE", "/api/v1/builder/drawings/3?revision=2", "", 204},
		{"DELETE", "/api/v1/builder/drawings/3?revision=x", "", 400},
	} {
		if w := f.request(t, c.method, c.path, c.body); w.Code != c.code {
			t.Errorf("%s %s: %d %s, want %d", c.method, c.path, w.Code, w.Body, c.code)
		}
	}
}

func TestBuilderMovingDrawingRoutes(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	body, _ := json.Marshal(BuilderDrawingInput{Name: "Flicker", Kind: "moving", Side: 16, GIF: base64.StdEncoding.EncodeToString([]byte("GIF89a moving"))})
	w := f.request(t, "POST", "/api/v1/builder/drawings", string(body))
	var got BuilderDrawing
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Kind != "moving" || got.GIF != base64.StdEncoding.EncodeToString([]byte("GIF89a moving")) ||
		len(got.Layers) != 0 || !strings.HasPrefix(got.Preview, "data:image/png;base64,") {
		t.Fatalf("moving drawing %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/drawings", `{"name":"x","kind":"moving","side":16,"gif":"not base64!"}`); w.Code != 400 {
		t.Fatalf("bad GIF: %d", w.Code)
	}
}
