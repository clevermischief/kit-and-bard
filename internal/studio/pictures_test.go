package studio

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/streams"
)

type fakePictures struct {
	err   error
	asked string
}

func (f *fakePictures) Picture(_ context.Context, raw string) ([]byte, string, error) {
	f.asked = raw
	if f.err != nil {
		return nil, "", f.err
	}
	return []byte("picture"), "image/png", nil
}

func TestFetchPictureChecksTheAddressAndNamesFailures(t *testing.T) {
	f := &fakePictures{}
	s, err := New(Options{Store: newFakeStore(), Yoto: &fakeYoto{}, Pictures: f, Now: func() time.Time { return time.UnixMilli(5) },
		Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	data, kind, err := s.FetchPicture(t.Context(), "http://nas.home/cat.png")
	if err != nil || kind != "image/png" || string(data) != "picture" || f.asked != "http://nas.home/cat.png" {
		t.Fatalf("picture = %q %q %v", data, kind, err)
	}
	for _, raw := range []string{"", "ftp://nas.home/cat.png", "http://user:pass@nas.home/cat.png", "http://nas.home/a cat.png"} {
		f.asked = ""
		if _, _, err := s.FetchPicture(t.Context(), raw); !errors.Is(err, ErrInvalid) || f.asked != "" {
			t.Errorf("%q: %v, fetched %q", raw, err, f.asked)
		}
	}
	for in, want := range map[error]error{streams.ErrNotImage: ErrPictureNotImage, streams.ErrPictureTooLarge: ErrPictureTooLarge,
		streams.ErrIconUnavailable: ErrPictureUnavailable, context.DeadlineExceeded: ErrPictureUnavailable} {
		f.err = in
		if _, _, err := s.FetchPicture(t.Context(), "https://example.com/cat.png"); !errors.Is(err, want) {
			t.Errorf("%v: %v, want %v", in, err, want)
		}
	}
	none := webIconService(t, &fakeWebIcons{})
	if _, _, err := none.FetchPicture(t.Context(), "https://example.com/cat.png"); !errors.Is(err, ErrNoStreamCheck) {
		t.Fatal("no fetcher:", err)
	}
}
