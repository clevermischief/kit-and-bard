package studio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

func (f *fakeStore) AddIconCatalog(_ context.Context, icon CatalogIcon) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.catalog == nil {
		f.catalog, f.catalogReads = map[string][]CatalogIcon{}, map[string]time.Time{}
	}
	if !slices.ContainsFunc(f.catalog[icon.Source], func(c CatalogIcon) bool { return c.MediaID == icon.MediaID }) {
		f.catalog[icon.Source] = append(f.catalog[icon.Source], icon)
	}
	return nil
}

func (f *fakeStore) SaveIconName(_ context.Context, _ time.Time, mediaID, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.names == nil {
		f.names = map[string]string{}
	}
	if name == "" {
		delete(f.names, mediaID)
	} else {
		f.names[mediaID] = name
	}
	return nil
}

func (f *fakeStore) IconNames(context.Context) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.names), nil
}

// fakeUploader answers as Yoto does: the media ID is the file's SHA-256.
type fakeUploader struct {
	files []string // content types sent
	sent  [][]byte
	err   error
}

func (f *fakeUploader) UploadIcon(_ context.Context, data []byte, contentType string) (yoto.UploadedIcon, error) {
	f.files, f.sent = append(f.files, contentType), append(f.sent, data)
	return yoto.UploadedIcon{MediaID: icons.MediaID(data), New: true}, f.err
}

func (f *fakeUploader) UploadCover(_ context.Context, data []byte, contentType string) (yoto.UploadedCover, error) {
	f.files, f.sent = append(f.files, contentType), append(f.sent, data)
	return yoto.UploadedCover{MediaID: "c1", MediaURL: "https://card-content.yotoplay.com/c1"}, f.err
}

func newSaveService(t *testing.T, up IconUploader, reader IconReader, now *time.Time) (*Service, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	opts := Options{Store: store, Yoto: &fakeYoto{}, Icons: reader, Now: func() time.Time { return *now },
		Logger: slog.New(slog.DiscardHandler)}
	opts.Uploader = up
	s, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}

func testPixels(c byte) []byte {
	pix := make([]byte, icons.Side*icons.Side*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = c, 40, 200, 255
	}
	return pix
}

func TestSaveIconUploadsOnceAndNamesIt(t *testing.T) {
	up, now := &fakeUploader{}, time.UnixMilli(1800000000000)
	s, store := newSaveService(t, up, nil, &now)
	saved, err := s.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(10), Name: "  Red   rocket "})
	if err != nil || saved.Reused || len(up.sent) != 1 || up.files[0] != "image/png" || up.sent[0][25] != 6 {
		t.Fatalf("saved %+v, %v; sent %v", saved, err, up.files)
	}
	if store.names[saved.MediaID] != "Red rocket" || store.pixels[saved.MediaID].Frames != 1 {
		t.Fatalf("names %v, pixels %+v", store.names, store.pixels[saved.MediaID])
	}
	checkPickerOffers(t, s, saved.MediaID, "Red rocket")

	again, err := s.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(10)})
	if err != nil || !again.Reused || again.MediaID != saved.MediaID || len(up.sent) != 1 || store.names[saved.MediaID] != "Red rocket" {
		t.Fatalf("again %+v, %v; uploads %d", again, err, len(up.sent))
	}
}

// checkPickerOffers expects the picker to offer only this upload, under its local name.
func checkPickerOffers(t *testing.T, s *Service, mediaID, name string) {
	t.Helper()
	list, err := s.Icons(t.Context())
	if err != nil || len(list.Icons) != 1 || list.Icons[0].Ref != "yoto:#"+mediaID ||
		list.Icons[0].Title != name || list.Icons[0].Sources != icons.FromUploads {
		t.Fatalf("picker %+v, %v", list.Icons, err)
	}
}

func TestSaveIconReusesTheSamePixels(t *testing.T) {
	up, now := &fakeUploader{}, time.UnixMilli(1800000000000)
	s, _ := newSaveService(t, up, nil, &now)
	pix := testPixels(90)
	still, err := s.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: pix})
	if err != nil {
		t.Fatal(err)
	}
	same, err := s.SaveIcon(t.Context(), NewIcon{Format: IconGIF, Data: stillGIF(t, pix)})
	if err != nil || !same.Reused || same.MediaID != still.MediaID || len(up.sent) != 1 {
		t.Fatalf("same %+v, %v; uploads %d", same, err, len(up.sent))
	}
}

func stillGIF(t *testing.T, pix []byte) []byte {
	t.Helper()
	c := color.NRGBA{pix[0], pix[1], pix[2], pix[3]}
	img := image.NewPaletted(image.Rect(0, 0, icons.Side, icons.Side), color.Palette{c, color.Black})
	var b bytes.Buffer
	if err := gif.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSaveIconRefusals(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, _ := newSaveService(t, &fakeUploader{}, nil, &now)
	big := image.NewPaletted(image.Rect(0, 0, 20, 20), color.Palette{color.Black})
	var b20 bytes.Buffer
	_ = gif.Encode(&b20, big, nil)
	for name, in := range map[string]NewIcon{
		"short pixels":  {Format: IconRGBA, Data: make([]byte, 100)},
		"20×20 GIF":     {Format: IconGIF, Data: b20.Bytes()},
		"not a GIF":     {Format: IconGIF, Data: []byte("\x89PNG")},
		"huge GIF":      {Format: IconGIF, Data: append([]byte("GIF89a"), make([]byte, icons.MaxGIFBytes)...)},
		"other format":  {Format: "png", Data: testPixels(1)},
		"long name":     {Format: IconRGBA, Data: testPixels(1), Name: strings.Repeat("a", 61)},
		"control chars": {Format: IconRGBA, Data: testPixels(1), Name: "a\u0007b"},
	} {
		if _, err := s.SaveIcon(t.Context(), in); !errors.Is(err, ErrIconInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	nobody, _ := newSaveService(t, nil, nil, &now)
	if _, err := nobody.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(1)}); !errors.Is(err, ErrIconsUnwritable) {
		t.Errorf("no uploader: %v", err)
	}
	failing, _ := newSaveService(t, &fakeUploader{err: yoto.ErrSignInRequired}, nil, &now)
	if _, err := failing.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(1)}); !errors.Is(err, yoto.ErrSignInRequired) {
		t.Errorf("signed out: %v", err)
	}
}

func TestSavedIconSurvivesAnOlderRead(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	reader := &fakeIcons{uploads: []yoto.UserIcon{{MediaID: "old"}}}
	s, store := newSaveService(t, &fakeUploader{}, reader, &now)
	saved, err := s.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(3)})
	if err != nil {
		t.Fatal(err)
	}
	ids := func() []string {
		var out []string
		for _, c := range store.catalog[CatalogUploads] {
			out = append(out, c.MediaID)
		}
		return out
	}
	if err := s.readIconCatalog(t.Context()); err != nil || !slices.Contains(ids(), saved.MediaID) || !slices.Contains(ids(), "old") {
		t.Fatalf("after a read that missed it: %v, %v", ids(), err)
	}
	now = now.Add(31 * time.Minute)
	if err := s.readIconCatalog(t.Context()); err != nil || slices.Contains(ids(), saved.MediaID) {
		t.Fatalf("Yoto's list wins after half an hour: %v, %v", ids(), err)
	}
}

func TestNameIcon(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, store := newSaveService(t, &fakeUploader{}, nil, &now)
	saved, _ := s.SaveIcon(t.Context(), NewIcon{Format: IconRGBA, Data: testPixels(5)})
	if err := s.NameIcon(t.Context(), "someone-else", "Moon"); !errors.Is(err, ErrIconNotFound) {
		t.Errorf("unknown icon: %v", err)
	}
	if err := s.NameIcon(t.Context(), saved.MediaID, "Moon"); err != nil || store.names[saved.MediaID] != "Moon" {
		t.Fatalf("%v, %v", err, store.names)
	}
	if err := s.NameIcon(t.Context(), saved.MediaID, " "); err != nil || len(store.names) != 0 {
		t.Fatalf("%v, %v", err, store.names)
	}
}
