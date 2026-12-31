package storage

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

// TestMovingDrawingsRoundTrip keeps a moving icon's GIF, near the 256 KiB a moving icon may
// be, as a drawing.
func TestMovingDrawingsRoundTrip(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	gif := append([]byte("GIF89a"), bytes.Repeat([]byte{7}, 250<<10)...)
	first := bytes.Repeat([]byte{1, 2, 3, 255}, 16*16)
	d, err := s.CreateDrawing(ctx, now, studio.Drawing{Name: "Flicker", Kind: studio.DrawingMoving, Preview: first, Doc: studio.DrawingDoc{Side: 16, GIF: gif}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Drawing(ctx, d.ID)
	if err != nil || got.Kind != studio.DrawingMoving || !bytes.Equal(got.Doc.GIF, gif) || len(got.Doc.Layers) != 0 || !bytes.Equal(got.Preview, first) {
		t.Fatalf("%v %d bytes: %v", got.Kind, len(got.Doc.GIF), err)
	}
	list, err := s.Drawings(ctx, 10)
	if err != nil || len(list) != 1 || list[0].Kind != studio.DrawingMoving || len(list[0].Doc.GIF) != 0 {
		t.Fatal("the list carries the kind but not the GIF", err)
	}
}

// TestMovingDrawingsMigrationKeepsStillDrawings upgrades a schema 6 store with a drawing in it.
func TestMovingDrawingsMigrationKeepsStillDrawings(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	db, err := openDatabase(t.Context(), filepath.Join(root, "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.close(t.Context()) }()
	steps, err := loadMigrations("studio")
	if err != nil || len(steps) < 7 {
		t.Fatal(len(steps), err)
	}
	backups := filepath.Join(root, "backups")
	if err := migrate(t.Context(), db.write, steps[:6], backups, "studio"); err != nil {
		t.Fatal(err)
	}
	doc := `{"side":16,"active":0,"layers":[{"id":"layer-1","visible":true,"opacity":1,"pixels":"AAAA"}]}`
	if _, err := db.write.ExecContext(t.Context(), `INSERT INTO pixel_drawings (revision, name, doc, preview, created_at, updated_at)
		VALUES (3, 'Moon', ?, ?, 1, 2)`, doc, bytes.Repeat([]byte{0}, 1024)); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), db.write, steps[:7], backups, "studio"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, db.write, 7)
	var kind, kept string
	var revision int
	if err := db.write.QueryRowContext(t.Context(), `SELECT kind, doc, revision FROM pixel_drawings WHERE name = 'Moon'`).Scan(&kind, &kept, &revision); err != nil {
		t.Fatal(err)
	}
	if kind != studio.DrawingStill || kept != doc || revision != 3 {
		t.Fatalf("after migration: %s rev %d %s", kind, revision, kept)
	}
	long := strings.Repeat("x", 393217)
	if _, err := db.write.ExecContext(t.Context(), `INSERT INTO pixel_drawings (revision, name, kind, doc, preview, created_at, updated_at)
		VALUES (1, 'Too long', 'moving', ?, X'00000000', 1, 1)`, long); err == nil {
		t.Fatal("a doc over 384 KiB was stored")
	}
}
