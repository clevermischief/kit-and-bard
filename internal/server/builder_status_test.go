package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

func listedDraft(t *testing.T, source *fakeBuilder) (BuilderDraftSummary, BuilderDraftList) {
	t.Helper()
	w := builderFixture(t, source).request(t, "GET", "/api/v1/builder/drafts", "")
	var list BuilderDraftList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Drafts) != 1 {
		t.Fatalf("list %d %s", w.Code, w.Body)
	}
	return list.Drafts[0], list
}

// The list says how a draft's audio stands. A file that has finished here counts as
// ready though the draft still names its upload, because opening the draft writes it in.
func TestBuilderDraftListSaysHowTheAudioStands(t *testing.T) {
	draft := studio.Draft{ID: 4, Revision: 2, Body: studio.Body{Draft: builder.Draft{Title: "Book", AutoAdd: true,
		Items: []builder.Item{{Title: "One", Upload: "up_1"}}}}}

	waiting, _ := listedDraft(t, &fakeBuilder{draft: draft, progress: studio.Progress{Waiting: 1}})
	if waiting.Waiting != 1 || waiting.Failed != 0 || waiting.Ready || !waiting.AutoAdd {
		t.Fatalf("a file still with Yoto: %+v", waiting)
	}
	failed, _ := listedDraft(t, &fakeBuilder{draft: draft, progress: studio.Progress{Failed: 1}})
	if failed.Failed != 1 || failed.Ready {
		t.Fatalf("a failed file: %+v", failed)
	}
	ready, _ := listedDraft(t, &fakeBuilder{draft: draft, ready: []string{"up_1"}})
	if !ready.Ready || ready.Waiting != 0 || ready.Failed != 0 {
		t.Fatalf("the file finished here, so the draft is ready: %+v", ready)
	}
	// Nothing on its way, but nothing chosen for the chapter either: not ready.
	draft.Body.Items = []builder.Item{{Title: "One"}}
	if unfinished, _ := listedDraft(t, &fakeBuilder{draft: draft}); unfinished.Ready {
		t.Fatalf("a chapter with no audio is not ready: %+v", unfinished)
	}
}

func TestBuilderDraftListCarriesRefusalsAndAddedCards(t *testing.T) {
	draft := studio.Draft{ID: 4, Revision: 2, Body: studio.Body{AddFailed: studio.AddFailedSignIn,
		Draft: builder.Draft{Title: "Book", Items: []builder.Item{{Title: "One", Upload: "up_1"}}}}}
	at := time.UnixMilli(1800000000000)
	got, list := listedDraft(t, &fakeBuilder{draft: draft, added: []studio.Added{{Draft: 9, Titles: []string{"Bedtime (1 of 2)", "Bedtime (2 of 2)"}, At: at}}})
	if got.AddFailed != studio.AddFailedSignIn || got.AutoAdd {
		t.Fatalf("summary %+v", got)
	}
	if len(list.Added) != 1 || list.Added[0].Draft != 9 || list.Added[0].At != 1800000000000 || len(list.Added[0].Titles) != 2 {
		t.Fatalf("added %+v", list.Added)
	}
	// No card added by itself is an empty list, never null: the page reads it as a list.
	w := builderFixture(t, &fakeBuilder{draft: draft}).request(t, "GET", "/api/v1/builder/drafts", "")
	if !strings.Contains(w.Body.String(), `"added":[]`) {
		t.Fatal("added must be a list", w.Body)
	}
	// An edited card never adds itself, whatever its draft says.
	draft.Body.AutoAdd, draft.Body.Edit = true, &studio.Edit{CardID: "cardA"}
	if edited, _ := listedDraft(t, &fakeBuilder{draft: draft}); edited.AutoAdd {
		t.Fatal("a draft that edits a card is shown as adding itself")
	}
	view := builderFixture(t, &fakeBuilder{draft: draft}).request(t, "GET", "/api/v1/builder/drafts/4", "")
	if view.Code != 200 || !strings.Contains(view.Body.String(), `"add_failed":"studio_sign_in_required"`) {
		t.Fatal("the open draft does not say why it was not added", view.Code, view.Body)
	}
}

func TestBuilderDraftListShowsEachKindOfCover(t *testing.T) {
	ready := yoto.DefaultCovers()[0]
	uploaded := "https://card-content.yotoplay.com/yoto/pub/own-cover"
	if yoto.UploadedCoverURL(uploaded) == "" {
		t.Fatal("the uploaded-cover address in this test is not one the cover rules accept")
	}
	for name, tc := range map[string]struct {
		body studio.Body
		want string
	}{
		"none chosen":          {studio.Body{}, ""},
		"still random":         {studio.Body{Draft: builder.Draft{Cover: "random_random"}}, ""},
		"ready-made":           {studio.Body{Draft: builder.Draft{Cover: ready.Name}}, "/api/v1/artwork/" + ready.URL + "/tile1"},
		"kept here":            {studio.Body{Draft: builder.Draft{Cover: builder.KeptCover(7)}}, "/api/v1/builder/covers/7/image"},
		"on Yoto":              {studio.Body{Draft: builder.Draft{Cover: uploaded}}, "/api/v1/artwork/" + uploaded + "/tile1"},
		"edited card, kept":    {studio.Body{Edit: &studio.Edit{CardID: "cardA", Cover: builder.KeptCover(3), CoverURL: "https://img.example/card.png"}}, "/api/v1/builder/covers/3/image"},
		"edited card, on Yoto": {studio.Body{Edit: &studio.Edit{CardID: "cardA", CoverURL: "https://img.example/card.png"}}, "/api/v1/artwork/https://img.example/card.png/tile1"},
		"edited card, new cover": {studio.Body{Draft: builder.Draft{Cover: ready.Name}, Edit: &studio.Edit{CardID: "cardA", CoverURL: "https://img.example/card.png"}},
			"/api/v1/artwork/" + ready.URL + "/tile1"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.body.Title = "Book"
			got, _ := listedDraft(t, &fakeBuilder{draft: studio.Draft{ID: 4, Revision: 1, Body: tc.body}})
			if got.CoverImage != tc.want {
				t.Fatalf("cover %q, want %q", got.CoverImage, tc.want)
			}
		})
	}
}

func TestBuilderAudioListenRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/audio/listen", `{"sha256":"sha_on_a_card"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"https://media.example/by-reference"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("listen", w.Code, w.Body, w.Header())
	}
	if w := f.request(t, "POST", "/api/v1/builder/audio/listen", `{"sha256":"sha_on_no_card"}`); w.Code != 404 || !strings.Contains(w.Body.String(), "track_not_found") {
		t.Fatal("audio on no card", w.Code, w.Body)
	}
	for _, body := range []string{`{"sha256":""}`, `{"sha256":"` + strings.Repeat("a", 129) + `"}`} {
		if w := f.request(t, "POST", "/api/v1/builder/audio/listen", body); w.Code != 400 {
			t.Fatal("a bad reference was accepted", w.Code, body)
		}
	}
}
