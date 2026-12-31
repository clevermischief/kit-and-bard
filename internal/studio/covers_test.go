package studio

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

func coverBytes(t *testing.T) (jpg, pngData []byte) {
	t.Helper()
	var a, b bytes.Buffer
	if jpeg.Encode(&a, image.NewNRGBA(image.Rect(0, 0, 64, 101)), nil) != nil || png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 20, 20))) != nil {
		t.Fatal("test pictures")
	}
	return a.Bytes(), b.Bytes()
}

func keptCover(t *testing.T, s *Service) Cover {
	t.Helper()
	finished, picture := coverBytes(t)
	digest, err := s.SaveCoverPicture(t.Context(), picture)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.SaveCover(t.Context(), testDesign(digest), finished)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func publishWithCover(t *testing.T, s *Service, cover string) (Draft, error) {
	t.Helper()
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Book", Cover: cover, Items: []builder.Item{audioItem("One", 60)}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Publish(t.Context(), d.ID, d.Revision)
	return d, err
}

func testText(text string) CoverDesignText {
	return CoverDesignText{Text: text, X: 0.5, Y: 0.1, Size: 0.1, Font: "round", Colour: "#ffffff", Effect: "shadow"}
}

func testDesign(digest string) CoverDesign {
	return CoverDesign{Version: 1, Background: CoverBackground{Kind: "blend", Colour: "#ffffff"},
		Pictures: []CoverDesignPicture{{Picture: digest, X: 0.5, Y: 0.5, Width: 1, CropWidth: 1, CropHeight: 1, Shape: "none"}}}
}

func TestKeptCoverGoesToYotoOnlyWhenTheCardIsMadeAndOnce(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	up := &fakeUploader{}
	s, store := newSaveService(t, up, nil, &now)
	y, ok := s.opts.Yoto.(*fakeYoto)
	if !ok {
		t.Fatal("not the fake Yoto")
	}
	c := keptCover(t, s)
	if len(up.sent) != 0 {
		t.Fatal("keeping a cover sent it to Yoto")
	}
	for range 2 { // a second card with the same cover uses the same address
		if _, err := publishWithCover(t, s, builder.KeptCover(c.ID)); err != nil {
			t.Fatal(err)
		}
	}
	if len(up.sent) != 1 || !bytes.Equal(up.sent[0], c.Image.Data) || len(y.created) != 2 {
		t.Fatalf("%d uploads, %d cards", len(up.sent), len(y.created))
	}
	for _, card := range y.created {
		if card.Metadata.Cover.ImageL != "https://card-content.yotoplay.com/c1" {
			t.Fatalf("%+v", card.Metadata.Cover)
		}
	}
	made, err := s.madeCover(t.Context(), "https://card-content.yotoplay.com/c1")
	if err != nil || made != builder.KeptCover(c.ID) || store.kept.covers[c.ID].SentTo == "" {
		t.Fatal(made, err)
	}
	if made, err := s.madeCover(t.Context(), "https://card-content.yotoplay.com/elsewhere"); err != nil || made != "" {
		t.Fatal(made, err)
	}
}

func TestPublishStopsWhenTheCoverCannotBeSent(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	down := errors.New("yoto is down")
	s, _ := newSaveService(t, &fakeUploader{err: down}, nil, &now)
	y, ok := s.opts.Yoto.(*fakeYoto)
	if !ok {
		t.Fatal("not the fake Yoto")
	}
	c := keptCover(t, s)
	for cover, want := range map[string]error{builder.KeptCover(c.ID): down, "kept:99": nil} {
		d, err := publishWithCover(t, s, cover)
		var problems builder.Problems
		if want == nil && (!errors.As(err, &problems) || problems[0].Code != builder.CodeCoverUnknown) || want != nil && !errors.Is(err, want) {
			t.Errorf("%s: %v", cover, err)
		}
		if _, err := s.Draft(t.Context(), d.ID); err != nil {
			t.Errorf("%s: the draft is gone: %v", cover, err)
		}
	}
	if len(y.created) != 0 {
		t.Fatal("a card was made without its cover")
	}
}

func TestUpdatedCardSendsItsKeptCover(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, _ := newSaveService(t, &fakeUploader{}, nil, &now)
	c := keptCover(t, s)
	d, err := s.savedDraft(t.Context(), builder.Draft{Cover: builder.KeptCover(c.ID)})
	if err != nil || yoto.CoverImageURL(d.Cover) != "https://card-content.yotoplay.com/c1" {
		t.Fatal(d.Cover, err)
	}
}

func TestSaveCoverRefusesWhatTheEditorCannotMake(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, _ := newSaveService(t, &fakeUploader{}, nil, &now)
	finished, picture := coverBytes(t)
	digest, err := s.SaveCoverPicture(t.Context(), picture)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*CoverDesign){
		"version":    func(d *CoverDesign) { d.Version = 2 },
		"background": func(d *CoverDesign) { d.Background.Kind = "stars" },
		"colour":     func(d *CoverDesign) { d.Background.Colour = "red" },
		"no picture": func(d *CoverDesign) { d.Pictures = nil },
		"too many":   func(d *CoverDesign) { d.Pictures = slices.Repeat(d.Pictures, 10) },
		"crop":       func(d *CoverDesign) { d.Pictures[0].CropX = 0.1 },
		"no crop":    func(d *CoverDesign) { d.Pictures[0].CropHeight = 0 },
		"turn":       func(d *CoverDesign) { d.Pictures[0].Turn = 200 },
		"shape":      func(d *CoverDesign) { d.Pictures[0].Shape = "blob" },
		"not kept":   func(d *CoverDesign) { d.Pictures[0].Picture = digest[1:] + "0" },
		"not a hash": func(d *CoverDesign) { d.Pictures[0].Picture = "../x" },
		"too small":  func(d *CoverDesign) { d.Pictures[0].Width = 0 },
		"empty text": func(d *CoverDesign) { d.Texts = []CoverDesignText{testText(" ")} },
		"long text":  func(d *CoverDesign) { d.Texts = []CoverDesignText{testText(strings.Repeat("a", 201))} },
		"texts":      func(d *CoverDesign) { d.Texts = slices.Repeat([]CoverDesignText{testText("a")}, 9) },
		"font": func(d *CoverDesign) {
			d.Texts = []CoverDesignText{{Text: "a", Size: 0.1, Font: "x", Colour: "#ffffff", Effect: "none"}}
		},
		"mark": func(d *CoverDesign) {
			d.Mark = &CoverMark{Kind: "star", At: "top-left", Colour: "#ffffff", Font: "round"}
		},
		"mark place": func(d *CoverDesign) {
			d.Mark = &CoverMark{Kind: "corner", At: "middle", Colour: "#ffffff", Font: "round"}
		},
		"out of view": func(d *CoverDesign) { d.Pictures[0].X = 90 },
	} {
		d := testDesign(digest)
		change(&d)
		if _, err := s.SaveCover(t.Context(), d, finished); !errors.Is(err, ErrCoverInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range [][]byte{nil, []byte("GIF89a"), make([]byte, MaxCoverImageBytes+1)} {
		if _, err := s.SaveCover(t.Context(), testDesign(digest), bad); !errors.Is(err, ErrCoverInvalid) {
			t.Errorf("image of %d bytes: %v", len(bad), err)
		}
		if _, err := s.SaveCoverPicture(t.Context(), bad); len(bad) < MaxCoverImageBytes && !errors.Is(err, ErrCoverInvalid) {
			t.Errorf("picture of %d bytes: %v", len(bad), err)
		}
	}
	if _, err := s.CoverPicture(t.Context(), "../x"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

func TestDesignKeepsWordsAndMarksAndNamesItsSeries(t *testing.T) {
	t.Parallel()
	d := testDesign(strings.Repeat("a", 64))
	if _, ok := d.Series(); ok || !validDesign(d) {
		t.Fatal("a design with no mark")
	}
	d.Texts = []CoverDesignText{testText("The Lantern Boat"), testText("Zoë\nAnd Friends")}
	d.Mark = &CoverMark{Kind: "spine", At: "top-left", Name: "  Lantern  Tales ", Number: "3", Colour: "#102030", Font: "story"}
	look, ok := d.Series()
	if !validDesign(d) || !ok || look != (CoverSeries{Name: "Lantern  Tales", Kind: "spine", At: "top-left", Colour: "#102030", Font: "story"}) {
		t.Fatalf("%v %+v", ok, look)
	}
	if SeriesKey(look.Name) != SeriesKey("lantern tales") {
		t.Fatal("spacing or capitals changed the series")
	}
	d.Mark.Name = " "
	if _, ok := d.Series(); ok {
		t.Fatal("a mark without a name is not a series to remember")
	}
}

func TestDesignTakesSeveralPicturesWithTheirLooks(t *testing.T) {
	t.Parallel()
	d := testDesign(strings.Repeat("a", 64))
	d.Pictures = slices.Repeat(d.Pictures, 9)
	d.Pictures[3].CropX, d.Pictures[3].CropWidth, d.Pictures[3].Turn, d.Pictures[3].Flip, d.Pictures[3].Shape = 0.3, 0.7, -12.5, true, "star"
	if !validDesign(d) {
		t.Fatal("refused")
	}
}
