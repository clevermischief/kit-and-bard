package yoto

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCardTitleUsesManagedReadAndOnlyKeepsTitleMetadata(t *testing.T) {
	var calls atomic.Int32
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.URL.Path != "/card/CardA" || req.Header.Get("Authorization") != "Bearer fake-access" {
			t.Error("unexpected metadata request")
		}
		return answer(200, `{"card":{"cardId":"CardA","title":"  Invented story  ","updatedAt":"v1","content":{"audioUrl":"private-url"},"userId":"private-owner"}}`), nil
	}))
	a := managedAPI(t, c, "one")
	for _, id := range []string{"", "../private", "http://evil.test", "a?token=secret", strings.Repeat("a", 33)} {
		if _, err := a.CardTitle(t.Context(), "fake-access", id); !errors.Is(err, ErrInvalidCardID) {
			t.Fatal("invalid card ID accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid IDs contacted upstream")
	}
	metadata, err := a.CardTitle(t.Context(), "fake-access", "CardA")
	if err != nil || metadata.Title != "Invented story" || metadata.UpdatedAt != "v1" || metadata.Presentation == nil || metadata.Presentation.CoverURL != NoCoverURL {
		t.Fatalf("metadata = %+v, %v", metadata, err)
	}
}

func TestCardTitleRejectsMalformedAndUnboundedMetadata(t *testing.T) {
	for _, body := range []string{`{}`, `{"card":null}`, `{"card":{"title":" "}}`,
		`{"card":{"title":42}}`, `{"card":{"cardId":"Other","title":"Wrong card"}}`,
		`{"card":{"title":"bad\u0000name"}}`, `{"card":{"title":"` + strings.Repeat("x", 513) + `"}}`,
		`{"card":{"title":"Fine","updatedAt":"` + strings.Repeat("x", 129) + `"}}`,
		`{"card":{"title":"Fine","updatedAt":"bad\nversion"}}`,
	} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		if _, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA"); err == nil {
			t.Fatal("malformed card metadata accepted")
		}
	}
}

func TestCardTitleCoalescesAndPreservesKnownReadRetries(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		attempt := calls.Add(1)
		select {
		case <-release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		if attempt == 1 {
			return answer(503, `{"private":"withheld"}`), nil
		}
		return answer(200, `{"card":{"title":"Shared title"}}`), nil
	}))
	a := managedAPI(t, c, "one")
	var workers sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		ctx := &observedContext{Context: context.Background(), selected: make(chan struct{})}
		workers.Go(func() {
			metadata, err := a.CardTitle(ctx, "fake-access", "CardA")
			if err == nil && metadata.Title != "Shared title" {
				err = errors.New("unexpected title")
			}
			results <- err
		})
		<-ctx.selected
	}
	close(release)
	workers.Wait()
	for range 8 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("upstream attempts = %d, want one shared retry", calls.Load())
	}
}

func TestCardTitleDenialsAreNotRetriedOrExposed(t *testing.T) {
	for _, status := range []int{401, 403, 404} {
		var calls atomic.Int32
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
			calls.Add(1)
			return answer(status, "private-body-secret"), nil
		}))
		_, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
		if err == nil || calls.Load() != 1 || strings.Contains(err.Error(), "private-body-secret") {
			t.Fatal("denied metadata was retried or disclosed upstream data")
		}
	}
}

func TestCardTitleKeepsBoundedChapterAndTrackIcons(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		return answer(200, `{"card":{"cardId":"CardA","title":"Invented story","content":{"chapters":[
			{"key":"c1","display":{"icon16x16":"yoto:#chapterIcon1"},"tracks":[{"key":"t1","display":{"icon16x16":"yoto:#trackIcon01"}},{"key":"t2"}]},
			{"key":"c2","tracks":[{"key":"t1","display":{"icon16x16":"yoto:#firstTrack1"}}]},
			{"key":"c3","display":{"icon16x16":"https://evil.test/x.png"}}]}}}`), nil
	}))
	metadata, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
	if err != nil {
		t.Fatal(err)
	}
	p, base := metadata.Presentation, "https://media-secure-v2.api.yotoplay.com/icons/"
	if p.Icon("c1", "t1") != base+"trackIcon01" || p.Icon("c1", "t2") != base+"chapterIcon1" {
		t.Fatal("track or chapter icon lost", p.Icons)
	}
	if p.Icon("c2", "") != base+"firstTrack1" || p.Icon("c3", "") != "" || p.Icon("", "t1") != "" {
		t.Fatal("fallback or unsafe icon handling wrong", p.Icons)
	}
}

func TestCardWithoutCoverShowsTheYellowUnicornUnlessOfficial(t *testing.T) {
	for body, want := range map[string]string{
		`{"card":{"cardId":"CardA","title":"Mine","userId":"someone"}}`:                                                            NoCoverURL,
		`{"card":{"cardId":"CardA","title":"Official","userId":"yoto"}}`:                                                           "",
		`{"card":{"cardId":"CardA","title":"Mine","metadata":{"cover":{"imageL":"https://cdn.yoto.io/myo-cover/bee_green.gif"}}}}`: "https://cdn.yoto.io/myo-cover/bee_green.gif",
		`{"card":{"cardId":"CardA","title":"Mine","metadata":{"cover":{"imageL":"http://bad.example/x.png"}}}}`:                    "",
	} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		metadata, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
		if err != nil || metadata.Presentation.CoverURL != want {
			t.Fatalf("%s: cover %q, want %q (%v)", body, metadata.Presentation.CoverURL, want, err)
		}
	}
}
