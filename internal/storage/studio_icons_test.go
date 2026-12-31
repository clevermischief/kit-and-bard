package storage

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

func TestStudioIconCatalogReplacesOneSourceAtATime(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	created := time.UnixMilli(1790000000000)
	if err := s.ReplaceIconCatalog(ctx, now, studio.CatalogYoto, []studio.CatalogIcon{{MediaID: "moon", Title: "Moon"}, {MediaID: "sun", Title: "Sun"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceIconCatalog(ctx, now, studio.CatalogUploads, []studio.CatalogIcon{{MediaID: "up1", CreatedAt: created}, {MediaID: "up1"}}); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	if err := s.ReplaceIconCatalog(ctx, later, studio.CatalogYoto, []studio.CatalogIcon{{MediaID: "sun", Title: "Sun"}}); err != nil {
		t.Fatal(err)
	}
	checkStudioIconCatalog(t, s, created)
	reads, err := s.IconCatalogReads(ctx)
	if err != nil || !reads[studio.CatalogYoto].Equal(later) || !reads[studio.CatalogUploads].Equal(now) {
		t.Fatal(reads, err)
	}
}

// checkStudioIconCatalog expects the one upload, kept once, and the named icon left after
// the second read.
func checkStudioIconCatalog(t *testing.T, s *Store, created time.Time) {
	t.Helper()
	list, err := s.IconCatalog(t.Context())
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	if list[0].Source != studio.CatalogUploads || list[0].MediaID != "up1" || !list[0].CreatedAt.Equal(created) ||
		list[1].Source != studio.CatalogYoto || list[1].MediaID != "sun" || list[1].Title != "Sun" || !list[1].CreatedAt.IsZero() {
		t.Fatalf("catalogue %+v", list)
	}
}

func TestStudioIconPixelsRoundTrip(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	first := bytes.Repeat([]byte{1, 2, 3, 255}, 16*16)
	read := icons.Pixels{Hash: strings.Repeat("a", 64), Width: 16, Height: 16, Frames: 3, First: first}
	if err := s.SaveIconPixels(ctx, now, "moon", read); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIconPixels(ctx, now, "text", icons.Pixels{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIconPixels(ctx, now, "bad", icons.Pixels{Hash: "short", Width: 16, Height: 16, Frames: 1}); err == nil {
		t.Fatal("a malformed row was kept")
	}
	got, err := s.IconPixels(ctx)
	if err != nil || len(got) != 2 || got["moon"].Hash != read.Hash || got["moon"].Frames != 3 || !bytes.Equal(got["moon"].First, first) ||
		got["text"].Hash != "" || len(got["text"].First) != 0 {
		t.Fatal(got, err)
	}
	if ids, err := s.IconPixelIDs(ctx); err != nil || !ids["moon"] || !ids["text"] || len(ids) != 2 {
		t.Fatal(ids, err)
	}
}

func TestStudioIconAddAndNames(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	for range 2 { // adding twice keeps one
		if err := s.AddIconCatalog(ctx, studio.CatalogIcon{Source: studio.CatalogUploads, MediaID: "new", CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := s.IconCatalog(ctx); err != nil || len(list) != 1 || list[0].MediaID != "new" || !list[0].CreatedAt.Equal(now) {
		t.Fatal(list, err)
	}
	for _, name := range []string{"Rocket", "Big rocket"} {
		if err := s.SaveIconName(ctx, now, "new", name); err != nil {
			t.Fatal(err)
		}
	}
	if names, err := s.IconNames(ctx); err != nil || len(names) != 1 || names["new"] != "Big rocket" {
		t.Fatal(names, err)
	}
	if err := s.SaveIconName(ctx, now, "new", ""); err != nil {
		t.Fatal(err)
	}
	if names, err := s.IconNames(ctx); err != nil || len(names) != 0 {
		t.Fatal(names, err)
	}
}

// checkDrawingUpdates renames the drawing, then expects the stale copy to be refused.
func checkDrawingUpdates(t *testing.T, s *Store, current, stale studio.Drawing) {
	t.Helper()
	current.Name = "Full moon"
	if got, err := s.UpdateDrawing(t.Context(), time.UnixMilli(1800000001000), current); err != nil || got.Revision != 2 {
		t.Fatal(got, err)
	}
	if _, err := s.UpdateDrawing(t.Context(), time.UnixMilli(1800000002000), stale); !errors.Is(err, studio.ErrConflict) {
		t.Fatalf("stale: %v", err)
	}
}

func TestStudioDrawingsRoundTrip(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	px := bytes.Repeat([]byte{9, 8, 7, 255}, 16*16)
	in := studio.Drawing{Name: "Moon", Kind: studio.DrawingStill, Preview: px, Doc: studio.DrawingDoc{Side: 16, Layers: []studio.DrawingLayer{{ID: "layer-1", Visible: true, Opacity: 0.5, Pixels: px}}}}
	d, err := s.CreateDrawing(ctx, now, in)
	if err != nil || d.ID == 0 || d.Revision != 1 {
		t.Fatal(d, err)
	}
	got, err := s.Drawing(ctx, d.ID)
	if err != nil || got.Name != "Moon" || got.Doc.Layers[0].Opacity != 0.5 || !bytes.Equal(got.Doc.Layers[0].Pixels, px) || !bytes.Equal(got.Preview, px) {
		t.Fatal(got, err)
	}
	checkDrawingUpdates(t, s, got, d)
	list, err := s.Drawings(ctx, 10)
	if err != nil || len(list) != 1 || list[0].Name != "Full moon" || len(list[0].Doc.Layers) != 0 {
		t.Fatal(list, err)
	}
	if n, err := s.DrawingCount(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	checkDrawingDelete(t, s, d.ID)
}

// checkDrawingDelete expects a stale delete refused, then the drawing at revision 2 gone.
func checkDrawingDelete(t *testing.T, s *Store, id int64) {
	t.Helper()
	if err := s.DeleteDrawing(t.Context(), id, 1); !errors.Is(err, studio.ErrConflict) {
		t.Fatalf("stale delete: %v", err)
	}
	if err := s.DeleteDrawing(t.Context(), id, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Drawing(t.Context(), id); !errors.Is(err, studio.ErrNotFound) {
		t.Fatalf("deleted: %v", err)
	}
}
