package storage

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

func testCover(digest string) studio.Cover {
	return studio.Cover{Image: studio.CoverFile{ContentType: "image/jpeg", Data: []byte("finished")},
		Design: studio.CoverDesign{Version: 1, Background: studio.CoverBackground{Kind: "blend", Colour: "#ffffff"},
			Pictures: []studio.CoverDesignPicture{{Picture: digest, X: 0.5, Y: 0.25, Width: 1, CropWidth: 1, CropHeight: 1, Shape: "none"}}}}
}

func TestCoversRoundTrip(t *testing.T) {
	t.Parallel()
	s, ctx, now := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio, t.Context(), time.UnixMilli(1800000000000)
	digest, picture := strings.Repeat("a", 64), studio.CoverFile{ContentType: "image/webp", Data: []byte("picture")}
	if _, err := s.SaveCover(ctx, now, testCover(digest)); !errors.Is(err, studio.ErrCoverInvalid) {
		t.Fatal("a cover without its picture:", err)
	}
	for range 2 { // the same picture again is kept once
		if err := s.SaveCoverPicture(ctx, now, digest, picture); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.CoverPicture(ctx, digest); err != nil || got.ContentType != "image/webp" || !bytes.Equal(got.Data, picture.Data) {
		t.Fatal(got, err)
	}
	want := testCover(digest)
	var err error
	if want.ID, err = s.SaveCover(ctx, now, want); err != nil {
		t.Fatal(err)
	}
	want.SentTo = "https://card-content.yotoplay.com/c1"
	if err := s.SetCoverSent(ctx, want.ID, want.SentTo); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Cover(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	if id, err := s.CoverSentTo(ctx, want.SentTo); err != nil || id != want.ID {
		t.Fatal(id, err)
	}
	for _, err := range []error{second(s.Cover(ctx, 99)), second(s.CoverSentTo(ctx, "x")), second(s.CoverPicture(ctx, "x")), s.SetCoverSent(ctx, 99, "x")} {
		if !errors.Is(err, studio.ErrNotFound) {
			t.Fatal(err)
		}
	}
}

func TestPruneCoversKeepsWhatIsUsed(t *testing.T) {
	t.Parallel()
	s, ctx, now := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio, t.Context(), time.UnixMilli(1800000000000)
	ids := map[string]int64{}
	save := func(name string, at time.Time) {
		digest := strings.Repeat(name, 64)
		if err := s.SaveCoverPicture(ctx, at, digest, studio.CoverFile{ContentType: "image/png", Data: []byte(name)}); err != nil {
			t.Fatal(err)
		}
		id, err := s.SaveCover(ctx, at, testCover(digest))
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	for _, name := range []string{"a", "b", "c"} { // left behind, in a draft, on a card
		save(name, now)
	}
	save("d", now.Add(48*time.Hour)) // just made
	if _, err := s.CreateDraft(ctx, now, studio.Body{Draft: builder.Draft{Title: "Book", Cover: builder.KeptCover(ids["b"])}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCoverSent(ctx, ids["c"], "https://card-content.yotoplay.com/c1"); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneCovers(ctx, now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, id := range ids {
		_, coverErr := s.Cover(ctx, id)
		_, pictureErr := s.CoverPicture(ctx, strings.Repeat(name, 64))
		if gone := name == "a"; errors.Is(coverErr, studio.ErrNotFound) != gone || errors.Is(pictureErr, studio.ErrNotFound) != gone {
			t.Errorf("%s: cover %v, picture %v", name, coverErr, pictureErr)
		}
	}
}

func TestSeriesLooksAreRememberedByName(t *testing.T) {
	t.Parallel()
	s, ctx, now := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio, t.Context(), time.UnixMilli(1800000000000)
	digest := strings.Repeat("a", 64)
	if err := s.SaveCoverPicture(ctx, now, digest, studio.CoverFile{ContentType: "image/png", Data: []byte("a")}); err != nil {
		t.Fatal(err)
	}
	for i, mark := range []studio.CoverMark{
		{Kind: "corner", At: "top-left", Name: "Lantern Tales", Number: "1", Colour: "#102030", Font: "round"},
		{Kind: "ribbon", At: "top-left", Name: "Other", Colour: "#ffffff", Font: "plain"},
		{Kind: "spine", At: "top-right", Name: "lantern  tales", Number: "2", Colour: "#405060", Font: "story"}, // the same series again
	} {
		c := testCover(digest)
		c.Design.Mark = &mark
		c.Design.Texts = []studio.CoverDesignText{{Text: "Words", X: 0.5, Y: 0.1, Size: 0.1, Font: "hand", Colour: "#ffffff", Effect: "none"}}
		id, err := s.SaveCover(ctx, now.Add(time.Duration(i)*time.Minute), c)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.Cover(ctx, id); err != nil || !reflect.DeepEqual(got.Design, c.Design) {
			t.Fatalf("%+v %v", got.Design, err)
		}
	}
	looks, err := s.CoverSeries(ctx, 10)
	want := []studio.CoverSeries{{Name: "lantern  tales", Kind: "spine", At: "top-right", Colour: "#405060", Font: "story"}, {Name: "Other", Kind: "ribbon", At: "top-left", Colour: "#ffffff", Font: "plain"}}
	if err != nil || !reflect.DeepEqual(looks, want) {
		t.Fatalf("%+v %v", looks, err)
	}
}
