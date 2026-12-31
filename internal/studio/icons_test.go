package studio

import (
	"context"
	"log/slog"
	"maps"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

func (f *fakeStore) ReplaceIconCatalog(_ context.Context, now time.Time, source string, list []CatalogIcon) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.catalog == nil {
		f.catalog, f.catalogReads = map[string][]CatalogIcon{}, map[string]time.Time{}
	}
	f.catalog[source], f.catalogReads[source] = list, now
	return nil
}

func (f *fakeStore) IconCatalog(context.Context) ([]CatalogIcon, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append(append([]CatalogIcon{}, f.catalog[CatalogUploads]...), f.catalog[CatalogYoto]...), nil
}

func (f *fakeStore) OwnIconPlacements(ctx context.Context) ([]icons.Icon, error) {
	cards, err := f.LibraryCards(ctx)
	var list []icons.Icon
	for _, c := range cards {
		for _, tr := range c.Tracks {
			list = append(list, icons.Icon{Ref: tr.Icon, Sources: icons.FromCards, Uses: []icons.Use{{CardID: c.ID, CardTitle: c.Title, Title: tr.Title}}})
		}
	}
	return list, err
}

func (f *fakeStore) IconCatalogReads(context.Context) (map[string]time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.catalogReads), nil
}

func (f *fakeStore) SaveIconPixels(_ context.Context, _ time.Time, mediaID string, p icons.Pixels) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pixels == nil {
		f.pixels = map[string]icons.Pixels{}
	}
	f.pixels[mediaID] = p
	return nil
}

func (f *fakeStore) IconPixels(context.Context) (map[string]icons.Pixels, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.pixels), nil
}

func (f *fakeStore) IconPixelIDs(context.Context) (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := map[string]bool{}
	for id := range f.pixels {
		ids[id] = true
	}
	return ids, nil
}

type fakeIcons struct {
	public      []yoto.PublicIcon
	uploads     []yoto.UserIcon
	publicReads int
	uploadReads int
	err         error
}

func (f *fakeIcons) PublicIcons(context.Context) ([]yoto.PublicIcon, error) {
	f.publicReads++
	return f.public, f.err
}

func (f *fakeIcons) UserIcons(context.Context) ([]yoto.UserIcon, error) {
	f.uploadReads++
	return f.uploads, f.err
}

func TestIndexReadsTheIconCatalogue(t *testing.T) {
	y := &fakeYoto{own: []yoto.OwnCard{{ID: "cardA", Title: "Bedtime", UpdatedAt: time.UnixMilli(1800000000000)}},
		bodies: map[string]yoto.OwnCardBody{"cardA": {ID: "cardA", Title: "Bedtime", Source: []byte(`{}`), Tracks: []yoto.OwnTrack{
			{Title: "Moonrise", ChapterKey: "01", TrackKey: "01", Type: "audio", Format: "opus", TrackURL: "yoto:#abc", Duration: 60, Icon: "yoto:#moon"},
			{Title: "Second part", ChapterKey: "01", TrackKey: "02", Type: "audio", Format: "opus", TrackURL: "yoto:#abd", Duration: 60, Icon: "yoto:#star"},
			{Title: "Stars", Chapter: 1, ChapterKey: "02", TrackKey: "01", Type: "audio", Format: "opus", TrackURL: "yoto:#def", Duration: 60, Icon: "yoto:#up1"},
		}}}}
	reader := &fakeIcons{
		public:  []yoto.PublicIcon{{MediaID: "moon", Title: " Moon "}, {MediaID: "not valid!", Title: "Bad"}, {MediaID: "apple", Title: "Apple"}},
		uploads: []yoto.UserIcon{{MediaID: "up1", CreatedAt: "2026-10-17T14:55:43.833Z"}, {MediaID: "up2", CreatedAt: ""}},
	}
	now := time.UnixMilli(1800000000000)
	s, store := newIconService(t, y, reader, func() time.Time { return now })
	s.index(t.Context())

	list, err := s.Icons(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := list.Icons
	want := map[string]icons.Icon{
		"yoto:#star":  {Title: "Second part", Sources: icons.FromCards, Count: 1},
		"yoto:#moon":  {Title: "Moon", Sources: icons.FromCards | icons.FromYoto, Count: 1},
		"yoto:#up1":   {Title: "Stars", Sources: icons.FromCards | icons.FromUploads, Count: 1},
		"yoto:#apple": {Title: "Apple", Sources: icons.FromYoto},
		"yoto:#up2":   {Sources: icons.FromUploads},
	}
	if len(got) != len(want) {
		t.Fatalf("icons %+v", got)
	}
	for _, icon := range got {
		w, ok := want[icon.Ref]
		if !ok || icon.Title != w.Title || icon.Sources != w.Sources || icon.Count != w.Count {
			t.Fatalf("icon %+v, want %+v", icon, w)
		}
	}
	if up := store.catalog[CatalogUploads]; up[0].CreatedAt.IsZero() || !up[1].CreatedAt.IsZero() {
		t.Fatalf("upload times %+v", up)
	}

	now = now.Add(7 * time.Hour)
	s.index(t.Context())
	if reader.publicReads != 1 || reader.uploadReads != 2 {
		t.Fatalf("named icons read %d times, uploads %d: named icons are read once a day", reader.publicReads, reader.uploadReads)
	}
}

func TestIconCatalogueSkippedWhenSignedOut(t *testing.T) {
	reader := &fakeIcons{err: yoto.ErrSignInRequired}
	y := &fakeYoto{}
	s, store := newIconService(t, y, reader, time.Now)
	s.index(t.Context())
	if reader.publicReads != 1 || store.catalogReads[CatalogYoto] != (time.Time{}) {
		t.Fatalf("reads %d, catalogue %+v", reader.publicReads, store.catalogReads)
	}
	if got, err := s.Icons(t.Context()); err != nil || len(got.Icons) != 0 {
		t.Fatal(got, err)
	}
}

func newIconService(t *testing.T, y *fakeYoto, reader IconReader, now func() time.Time) (*Service, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	s, err := New(Options{Store: store, Yoto: y, Icons: reader, Now: now, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}
