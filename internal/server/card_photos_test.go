package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"kitandbard/internal/library"
)

type jukeboxPhotoFixture struct{ refs map[string]library.PhotoRef }

func (f jukeboxPhotoFixture) CardPhotos(context.Context) (map[string]library.PhotoRef, error) {
	return f.refs, nil
}
func (jukeboxPhotoFixture) CardPhoto(context.Context, string) ([]byte, error) {
	return []byte("approved front"), nil
}
func (jukeboxPhotoFixture) ChangeCardPhoto(context.Context, library.PhotoChange) error {
	return library.ErrPhotoChanged
}

func TestJukeboxPrivateFrontOnlyServedForGrantedVisibleCard(t *testing.T) {
	a, b, h := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("e", 64)
	photos := jukeboxPhotoFixture{refs: map[string]library.PhotoRef{"CardA": {Key: a, Preferred: true}, "CardB": {Key: b, Preferred: true}, "CardH": {Key: h, Preferred: true}}}
	f, store, _ := keyFixtureWith(t, "none", nil, func(o *AccountOptions) { o.Photos = photos })
	base := "/api/herald/v1/art/" + store.j.ArtPass() + "/photo-"
	for key, want := range map[string]int{a: 200, b: 404, h: 404} {
		got := heraldRequest(t, f, heraldCall{"GET", base + key, "", "", ""})
		if got.Code != want {
			t.Fatalf("photo access = %d, want %d", got.Code, want)
		}
		if want == 200 && (got.Body.String() != "approved front" || !strings.Contains(got.Header().Get("Cache-Control"), "no-store")) {
			t.Fatal("unexpected response for private front")
		}
	}
	store.j.Cards = []string{"CardB"}
	if got := heraldRequest(t, f, heraldCall{"GET", base + a, "", "", ""}); got.Code != 404 {
		t.Fatal("removed grant still serves photo")
	}
}

type recordingPhotoStore struct {
	jukeboxPhotoFixture
	saved []library.PhotoChange
}

func (s *recordingPhotoStore) ChangeCardPhoto(_ context.Context, change library.PhotoChange) error {
	s.saved = append(s.saved, change)
	return nil
}

func TestAdultPhotoWriteRequiresAVisibleMembership(t *testing.T) {
	photos := &recordingPhotoStore{}
	f, _, _ := keyFixtureWith(t, "none", nil, func(o *AccountOptions) {
		o.Photos = photos
		o.Random = bytes.NewReader(make([]byte, 32))
	})
	var imageBytes bytes.Buffer
	if err := jpeg.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 32, 64)), nil); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(photoInput{Action: "save", JPEG: imageBytes.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"CardH", "Unknown"} {
		if w := f.request(t, "PUT", "/api/v1/cards/"+id+"/photo", string(body)); w.Code != 409 {
			t.Fatal("photo change admitted for missing or hidden card", w.Code)
		}
	}
	w := f.request(t, "PUT", "/api/v1/cards/CardA/photo", string(body))
	if w.Code != 200 || !strings.Contains(w.Body.String(), photoPrefix+strings.Repeat("0", 64)) || len(photos.saved) != 1 {
		t.Fatal("photo response", w.Code, w.Body)
	}
	if got := photos.saved[0]; got.CardID != "CardA" || got.Action != "save" || len(got.JPEG) == 0 {
		t.Fatal("incorrect photo record")
	}
}

func TestCardFrontAcceptsBoundedJPEGAndStripsExtraData(t *testing.T) {
	var src bytes.Buffer
	if err := jpeg.Encode(&src, image.NewRGBA(image.Rect(0, 0, 90, 140)), nil); err != nil {
		t.Fatal(err)
	}
	src.WriteString("private-extra-data")
	data, ok := croppedJPEG(src.Bytes())
	if !ok || bytes.Contains(data, []byte("private-extra-data")) {
		t.Fatal("photo was not normalized")
	}
	src.Reset()
	if err := jpeg.Encode(&src, image.NewRGBA(image.Rect(0, 0, 769, 2)), nil); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, []byte("broken"), src.Bytes(), make([]byte, 1+256<<10)} {
		if _, ok := croppedJPEG(bad); ok {
			t.Fatal("unusable photo accepted")
		}
	}
}
