package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

type fakeImages struct {
	data  map[string][]byte // by reference; missing is a failed fetch
	reads map[string]int
	kept  map[string]bool
}

func (f *fakeImages) KeepIcon(_ context.Context, ref string) error {
	if f.kept == nil {
		f.kept = map[string]bool{}
	}
	f.kept[ref] = true
	return nil
}

func (f *fakeImages) IconImage(_ context.Context, ref string) ([]byte, error) {
	f.reads[ref]++
	if data, ok := f.data[ref]; ok {
		return data, nil
	}
	return nil, errors.New("fetch failed")
}

func redIcon(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.SetNRGBA(3, 3, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestIconImagesReadOnceAndFolded(t *testing.T) {
	reader := &fakeIcons{uploads: []yoto.UserIcon{{MediaID: "up1"}, {MediaID: "up2"}, {MediaID: "gone"}, {MediaID: "text"}}}
	images := &fakeImages{reads: map[string]int{}, data: map[string][]byte{
		"yoto:#up1": redIcon(t), "yoto:#up2": redIcon(t), "yoto:#text": []byte("not an image"),
	}}
	now := time.UnixMilli(1800000000000)
	store := newFakeStore()
	s, err := New(Options{Store: store, Yoto: &fakeYoto{}, Icons: reader, Images: images, Now: func() time.Time { return now },
		Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	s.index(t.Context())
	checkFoldedUploads(t, s, store, now)
	if !images.kept["yoto:#up1"] || !images.kept["yoto:#gone"] {
		t.Fatalf("kept %v: every icon's image is kept, also one not fetched yet", images.kept)
	}

	now = now.Add(time.Hour)
	s.index(t.Context())
	if images.reads["yoto:#up1"] != 1 || images.reads["yoto:#text"] != 1 || images.reads["yoto:#gone"] != 1 {
		t.Fatalf("reads %v: an image is read once, and a failed one not again within a day", images.reads)
	}
	now = now.Add(iconImageRetry)
	s.index(t.Context())
	if images.reads["yoto:#gone"] != 2 || images.reads["yoto:#up1"] != 1 {
		t.Fatalf("reads %v: a failed image is tried again after a day", images.reads)
	}
}

// checkFoldedUploads expects the two identical uploads as one entry, the text kept without
// pixels and the failed fetch not read.
func checkFoldedUploads(t *testing.T, s *Service, store *fakeStore, now time.Time) {
	t.Helper()
	list, err := s.Icons(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if list.Read != 3 || list.Total != 4 || len(list.Icons) != 3 || list.Reads[CatalogUploads] != now {
		t.Fatalf("list %+v", list)
	}
	i := slices.IndexFunc(list.Icons, func(ic icons.Icon) bool { return ic.Ref == "yoto:#up1" })
	if i < 0 || !slices.Equal(list.Icons[i].SameAs, []string{"yoto:#up2"}) || list.Icons[i].Width != 16 {
		t.Fatalf("icons %+v: identical uploads are one entry", list.Icons)
	}
	if store.pixels["text"].Hash != "" || store.pixels["up1"].Hash == "" {
		t.Fatalf("pixels %+v", store.pixels)
	}
}

func TestIconImagesAllReadInOneIndex(t *testing.T) {
	reader := &fakeIcons{}
	images := &fakeImages{reads: map[string]int{}, data: map[string][]byte{}}
	for i := range 250 {
		id := fmt.Sprintf("up%03d", i)
		reader.uploads = append(reader.uploads, yoto.UserIcon{MediaID: id})
		images.data["yoto:#"+id] = redIcon(t)
	}
	s, err := New(Options{Store: newFakeStore(), Yoto: &fakeYoto{}, Icons: reader, Images: images,
		Now: func() time.Time { return time.UnixMilli(1800000000000) }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	s.index(t.Context())
	list, err := s.Icons(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if list.Read != 250 || list.Total != 250 || len(images.reads) != 250 {
		t.Fatalf("read %d of %d, fetched %d: one index reads every new image", list.Read, list.Total, len(images.reads))
	}
}
