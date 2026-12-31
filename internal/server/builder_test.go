package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/artwork"
	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/modules"
	"kitandbard/internal/streams"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

type fakeBuilder struct {
	BuilderHistory
	draft     studio.Draft
	err       error
	sent      string
	deleted   int64
	refreshed int
	icons     []icons.Icon
	cover     studio.Cover
	ready     []string        // uploads that have finished here
	progress  studio.Progress // how the rest of the draft's audio stands
	added     []studio.Added
}

func (f *fakeBuilder) Limits() builder.Limits { return builder.DefaultLimits() }
func (f *fakeBuilder) Numerals(context.Context) ([]string, error) {
	return []string{"yoto:#numberOne", ""}, nil
}
func (f *fakeBuilder) Drafts(context.Context) ([]studio.Draft, error) {
	return []studio.Draft{f.draft}, f.err
}
func (f *fakeBuilder) Draft(context.Context, int64) (studio.Draft, error) { return f.draft, f.err }
func (f *fakeBuilder) CreateDraft(_ context.Context, d builder.Draft) (studio.Draft, error) {
	f.draft = studio.Draft{ID: 3, Revision: 1, UpdatedAt: time.UnixMilli(1800000000000), Body: studio.Body{Draft: d}}
	return f.draft, f.err
}
func (f *fakeBuilder) UpdateDraft(_ context.Context, id, revision int64, d builder.Draft) (studio.Draft, error) {
	f.draft = studio.Draft{ID: id, Revision: revision + 1, Body: studio.Body{Draft: d, Cards: f.draft.Body.Cards}}
	return f.draft, f.err
}
func (f *fakeBuilder) DeleteDraft(_ context.Context, id, _ int64) error {
	f.deleted = id
	return f.err
}
func (f *fakeBuilder) Publish(context.Context, int64, int64) (studio.Published, error) {
	return studio.Published{Draft: f.draft, Cards: []studio.PublishedCard{{CardID: "cardA", Title: "Book", Items: 1, Seconds: 60.4}}}, f.err
}
func (f *fakeBuilder) Slot(context.Context) (yoto.UploadSlot, error) {
	return yoto.UploadSlot{ID: "up_1", URL: "https://uploads.example/up_1?sig=x"}, f.err
}
func (f *fakeBuilder) Sent(id, filename string, _ bool) (studio.Upload, error) {
	f.sent = id + ":" + filename
	return studio.Upload{ID: id, State: studio.UploadTranscoding}, f.err
}
func (f *fakeBuilder) UploadState(id string) (studio.Upload, bool) {
	return studio.Upload{ID: id, State: studio.UploadReady, Audio: &builder.AudioRef{SHA256: "abc", Format: "opus", Duration: 1.5}}, id == "up_1"
}
func (f *fakeBuilder) Audio(context.Context) ([]studio.Audio, error) {
	return []studio.Audio{{AudioRef: builder.AudioRef{SHA256: "abc", Format: "opus"}, Title: "One", Source: "upload"}}, f.err
}

func (f *fakeBuilder) Library(context.Context) ([]studio.LibraryCard, error) {
	one := &builder.AudioRef{SHA256: "abc", Format: "opus", Duration: 61.5, FileSize: 900}
	two := &builder.AudioRef{SHA256: "def", Format: "opus", Duration: 10.6, FileSize: 100}
	return []studio.LibraryCard{{ID: "cardA", Title: "Bedtime", CoverURL: "https://card-content.yotoplay.com/cover.png", UpdatedAt: time.UnixMilli(5), Editable: true,
		Tracks: []studio.LibraryTrack{
			{Chapter: 0, ChapterKey: "01", TrackKey: "01", Title: "One", Audio: one, Icon: "yoto:#icon_one1", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/icon_one1"},
			{Chapter: 1, ChapterKey: "02", TrackKey: "01", Title: "Two", Audio: two},
			{Chapter: 1, ChapterKey: "02", TrackKey: "02", Title: "Radio", StreamURL: "https://radio.example/live"},
		}}}, f.err
}

func (f *fakeBuilder) ListenURL(_ context.Context, card, chapter, track string) (string, error) {
	if card == "cardA" && chapter == "01" && track == "01" {
		return "https://media.example/one", nil
	}
	return "", studio.ErrNotFound
}

// Standing folds in the files the fake says have finished: every upload named in ready.
func (f *fakeBuilder) Standing(d builder.Draft) (builder.Draft, studio.Progress) {
	d.Items = slices.Clone(d.Items)
	for i := range d.Items {
		if it := &d.Items[i]; it.Audio == nil && slices.Contains(f.ready, it.Upload) {
			it.Audio, it.Upload = &builder.AudioRef{SHA256: "sha_" + it.Upload, Format: "opus", Duration: 60, FileSize: 10}, ""
		}
	}
	return d, f.progress
}

func (f *fakeBuilder) Added() []studio.Added { return f.added }

func (f *fakeBuilder) ListenAudio(_ context.Context, sha256 string) (string, error) {
	if sha256 == "sha_on_a_card" {
		return "https://media.example/by-reference", nil
	}
	return "", studio.ErrNotFound
}

func (f *fakeBuilder) EditCard(_ context.Context, cardID string) (studio.Draft, error) {
	if cardID != "cardA" {
		return studio.Draft{}, studio.ErrNotFound
	}
	body := studio.Body{Draft: builder.Draft{Title: "Bedtime", Items: []builder.Item{{Title: "Two parts", Chapter: "02", Kept: &builder.Kept{Tracks: 2, Seconds: 140}}}},
		Edit: &studio.Edit{CardID: "cardA", UpdatedAt: 5}}
	return studio.Draft{ID: 9, Revision: 1, UpdatedAt: time.UnixMilli(5), Body: body}, f.err
}

func (f *fakeBuilder) UndoUpdate(_ context.Context, cardID string) error {
	if cardID != "cardA" {
		return studio.ErrNotFound
	}
	return f.err
}

func (f *fakeBuilder) IndexState() studio.Indexing {
	return studio.Indexing{Finished: time.UnixMilli(1800000000000)}
}

func (f *fakeBuilder) RefreshIndex(force bool) {
	if force {
		f.refreshed++
	}
}

func (f *fakeBuilder) CheckStream(_ context.Context, raw string, _ bool) (studio.StreamCheck, error) {
	if raw == "ftp://x" {
		return studio.StreamCheck{}, studio.ErrInvalid
	}
	return studio.StreamCheck{Checked: streams.Checked{Result: streams.Result{Status: "up", Format: "mp3"}, CheckedAt: time.UnixMilli(5)},
		ListenURL: raw, Inline: true}, f.err
}

type fakeArtwork struct{}

func (fakeArtwork) Read(context.Context, string) ([]byte, string, error) {
	return nil, "", studio.ErrNotFound
}
func (fakeArtwork) Tile(context.Context, string) ([]byte, string, error) {
	return nil, "", studio.ErrNotFound
}
func (fakeArtwork) Status() artwork.Status         { return artwork.Status{} }
func (fakeArtwork) URL(raw, version string) string { return "/api/v1/artwork/" + raw + version }
func (fakeArtwork) CoverURL(raw, version string) string {
	return "/api/v1/artwork/" + raw + version + "/tile1"
}

func builderFixture(t *testing.T, source BuilderService) *accountFixture {
	t.Helper()
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) {
			o.Modules, o.StudioVault, o.Artwork = modules.Both, o.Vault, fakeArtwork{}
			if source != nil {
				o.Builder = source
			}
		})
	return f
}

func TestBuilderDraftRoutes(t *testing.T) {
	source := &fakeBuilder{}
	f := builderFixture(t, source)
	body := `{"revision":0,"draft":{"title":"Book","loudnorm":false,"items":[{"title":"One","upload":"up_1"}]}}`
	w := f.request(t, "POST", "/api/v1/builder/drafts", body)
	var view BuilderDraftView
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.ID != 3 || view.UpdatedAt != 1800000000000 {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	if len(view.Problems) != 1 || view.Problems[0].Code != builder.CodeAudioPending || len(view.Plan) != 1 || view.Plan[0].Title != "Book" {
		t.Fatalf("view %+v", view)
	}
	if w := f.request(t, "PUT", "/api/v1/builder/drafts/3", `{"revision":0,"draft":{"title":"x","loudnorm":false,"items":[]}}`); w.Code != 400 {
		t.Fatal("update without revision", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/builder/drafts/3", `{"revision":1,"draft":{"title":"x","loudnorm":false,"items":[]}}`); w.Code != 200 {
		t.Fatal("update", w.Code, w.Body)
	}
	if w := f.request(t, "DELETE", "/api/v1/builder/drafts/3?revision=2", ""); w.Code != 204 || source.deleted != 3 {
		t.Fatal("delete", w.Code)
	}
	checkDraftList(t, f)
}

func TestBuilderLargeDraftFitsBodyLimit(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	items := make([]string, 400)
	for i := range items {
		items[i] = `{"title":"` + strings.Repeat("t", 100) + `","audio":{"sha256":"` + strings.Repeat("a", 64) + `","format":"opus","duration":1,"file_size":1,"loudnorm":false}}`
	}
	body := `{"revision":0,"draft":{"title":"Book","loudnorm":false,"items":[` + strings.Join(items, ",") + `]}}`
	if len(body) < 64<<10 {
		t.Fatal("body too small to test the limit", len(body))
	}
	if w := f.request(t, "POST", "/api/v1/builder/drafts", body); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestBuilderUploadAndPublishRoutes(t *testing.T) {
	source := &fakeBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "POST", "/api/v1/builder/upload-url", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"upload_id":"up_1"`) {
		t.Fatal("slot", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/uploads/up_1/sent", `{"filename":"One.mp3","loudnorm":true}`); w.Code != 202 || source.sent != "up_1:One.mp3" {
		t.Fatal("sent", w.Code, source.sent)
	}
	if w := f.request(t, "GET", "/api/v1/builder/uploads/up_1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"format":"opus"`) {
		t.Fatal("state", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/uploads/up_2", ""); w.Code != 404 {
		t.Fatal("unknown upload", w.Code)
	}
	if w := f.request(t, "GET", "/api/v1/builder/uploads/a%20b", ""); w.Code != 400 {
		t.Fatal("bad upload ID", w.Code)
	}
	w = f.request(t, "POST", "/api/v1/builder/drafts/3/publish", `{"revision":1}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"card_id":"cardA"`) || !strings.Contains(w.Body.String(), `"seconds":60`) {
		t.Fatal("publish", w.Code, w.Body)
	}
}

func TestBuilderLibraryRoutes(t *testing.T) {
	source := &fakeBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/library", "")
	var view BuilderLibrary
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.IndexedAt != 1800000000000 || len(view.Uploads) != 1 || len(view.Cards) != 1 {
		t.Fatal("library", w.Code, w.Body)
	}
	assertLibraryCard(t, view.Cards[0])
	if w := f.request(t, "POST", "/api/v1/builder/library/refresh", ""); w.Code != 202 || source.refreshed != 1 {
		t.Fatal("refresh", w.Code, w.Body)
	}
}

func assertLibraryCard(t *testing.T, card BuilderLibraryCard) {
	t.Helper()
	if card.Chapters != 2 || card.Seconds != 72 || card.Bytes != 1000 || len(card.Tracks) != 3 || card.Tracks[2].StreamURL == "" {
		t.Fatalf("card %+v", card)
	}
	if !strings.HasPrefix(card.CoverURL, "/api/v1/artwork/") || !strings.HasPrefix(card.Tracks[0].IconURL, "/api/v1/artwork/") || card.Tracks[0].Icon != "yoto:#icon_one1" {
		t.Fatalf("images %+v", card)
	}
}

func TestBuilderListenRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/library/cardA/listen", `{"chapter_key":"01","track_key":"01"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"https://media.example/one"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("listen", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/library/cardA/listen", `{"chapter_key":"09","track_key":"01"}`); w.Code != 404 {
		t.Fatal("unknown track", w.Code)
	}
}

func TestBuilderEditRoutes(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/library/cardA/edit", "")
	var view BuilderDraftView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.EditCard != "cardA" || len(view.Problems) != 0 || view.Plan[0].CardID != "cardA" {
		t.Fatal("edit", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/library/other/edit", ""); w.Code != 404 {
		t.Fatal("edit unknown card", w.Code)
	}
	if w := f.request(t, "POST", "/api/v1/builder/library/cardA/undo", ""); w.Code != 204 {
		t.Fatal("undo", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/library/other/undo", ""); w.Code != 404 {
		t.Fatal("nothing to undo", w.Code)
	}
	for _, tc := range []struct {
		err  error
		code string
	}{{studio.ErrCardChanged, "card_changed"}, {studio.ErrNotEditable, "card_not_editable"}} {
		g := builderFixture(t, &fakeBuilder{err: tc.err})
		if w := g.request(t, "POST", "/api/v1/builder/drafts/3/publish", `{"revision":1}`); w.Code != 409 || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatal(tc.code, w.Code, w.Body)
		}
	}
}

func TestBuilderStreamCheckRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/streams/check", `{"url":"https://radio.example/live","fresh":true}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"up"`) || !strings.Contains(w.Body.String(), `"listen_url":"https://radio.example/live"`) ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("check", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/streams/check", `{"url":"ftp://x"}`); w.Code != 400 {
		t.Fatal("bad address", w.Code)
	}
}

func TestBuilderErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{builder.Problems{{Item: 1, Code: builder.CodeAudioPending}}, 422},
		{studio.ErrNotFound, 404},
		{studio.ErrConflict, 409},
		{studio.ErrBusy, 429},
		{yoto.ErrSignInRequired, 409},
		{context.DeadlineExceeded, 503},
	} {
		f := builderFixture(t, &fakeBuilder{err: tc.err})
		if w := f.request(t, "POST", "/api/v1/builder/drafts/3/publish", `{"revision":1}`); w.Code != tc.want {
			t.Fatal(tc.err, w.Code, w.Body)
		}
	}
	if w := builderFixture(t, nil).request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 503 {
		t.Fatal("no builder", w.Code)
	}
}

func TestBuilderAbsentWithoutStudio(t *testing.T) {
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) { o.Builder = &fakeBuilder{} })
	if w := f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code == 200 {
		t.Fatal("builder routes in a Players-only install")
	}
}

func checkDraftList(t *testing.T, f *accountFixture) {
	t.Helper()
	if w := f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"upload_bytes":104857600`) ||
		!strings.Contains(w.Body.String(), `"numerals":[{"icon":"yoto:#numberOne","url":"/api/v1/artwork/`) || !strings.Contains(w.Body.String(), `{"icon":"","url":""}]`) {
		t.Fatal("list", w.Code, w.Body)
	}
}
