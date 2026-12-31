package studio

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

type fakeStore struct {
	beforeUpdate func() // runs before a draft is written, to hold the write back

	mu       sync.Mutex
	drafts   map[int64]Draft
	next     int64
	audio    []Audio
	cards    map[string]string // card ID -> title
	indexed  map[string]time.Time
	library  map[string]IndexedCard
	versions []cardVersion

	catalog      map[string][]CatalogIcon
	catalogReads map[string]time.Time
	pixels       map[string]icons.Pixels
	names        map[string]string
	drawings     map[int64]Drawing
	nextDrawing  int64
	copied       []Copied
	made         map[string]Made
	kept         fakeCovers
}

func newFakeStore() *fakeStore {
	return &fakeStore{drafts: map[int64]Draft{}, cards: map[string]string{}, indexed: map[string]time.Time{}, library: map[string]IndexedCard{}}
}

func (f *fakeStore) CreateDraft(_ context.Context, now time.Time, b Body) (Draft, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	d := Draft{ID: f.next, Revision: 1, UpdatedAt: now, Body: b}
	f.drafts[d.ID] = d
	return d, nil
}

func (f *fakeStore) Draft(_ context.Context, id int64) (Draft, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.drafts[id]
	if !ok {
		return Draft{}, ErrNotFound
	}
	return d, nil
}

func (f *fakeStore) Drafts(context.Context, int) ([]Draft, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Draft, 0, len(f.drafts))
	for _, d := range f.drafts {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Draft) int { return int(b.ID - a.ID) })
	return out, nil
}

func (f *fakeStore) UpdateDraft(_ context.Context, now time.Time, d Draft) (Draft, error) {
	if f.beforeUpdate != nil {
		f.beforeUpdate()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.drafts[d.ID]
	switch {
	case !ok:
		return Draft{}, ErrNotFound
	case cur.Revision != d.Revision:
		return Draft{}, ErrConflict
	}
	d.Revision++
	d.UpdatedAt = now
	f.drafts[d.ID] = d
	return d, nil
}

func (f *fakeStore) DeleteDraft(_ context.Context, id, _ int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.drafts, id)
	return nil
}

func (f *fakeStore) DraftForCard(_ context.Context, cardID string) (Draft, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.drafts {
		if d.Body.Edit != nil && d.Body.Edit.CardID == cardID {
			return d, true, nil
		}
	}
	return Draft{}, false, nil
}

func (f *fakeStore) SaveCardVersion(_ context.Context, _ time.Time, cardID string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.versions = append(f.versions, cardVersion{cardID, body})
	return nil
}

func (f *fakeStore) LatestCardVersion(_ context.Context, cardID string) (int64, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.versions) - 1; i >= 0; i-- {
		if f.versions[i].card == cardID {
			return int64(i + 1), f.versions[i].body, nil
		}
	}
	return 0, nil, ErrNotFound
}

func (f *fakeStore) DeleteCardVersion(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.versions[id-1].card = ""
	return nil
}

type cardVersion struct {
	card string
	body []byte
}

func (f *fakeStore) SaveAudio(_ context.Context, a Audio) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audio = append(f.audio, a)
	return nil
}

func (f *fakeStore) Audio(context.Context, int) ([]Audio, error) { return nil, nil }

func (f *fakeStore) SaveCard(_ context.Context, _ time.Time, id, title string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !json.Valid(body) {
		return errors.New("bad body")
	}
	f.cards[id] = title
	return nil
}

func (f *fakeStore) CardVersions(context.Context) (map[string]time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	versions := map[string]time.Time{}
	for id, at := range f.indexed {
		versions[id] = at
	}
	return versions, nil
}

func (f *fakeStore) SaveIndexedCard(_ context.Context, _ time.Time, card IndexedCard) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.indexed[card.ID] = card.UpdatedAt
	f.library[card.ID] = card
	return nil
}

func (f *fakeStore) ForgetCard(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.indexed, id)
	delete(f.library, id)
	return nil
}

func (f *fakeStore) LibraryCards(context.Context) ([]LibraryCard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var cards []LibraryCard
	for _, c := range f.library {
		cards = append(cards, LibraryCard{ID: c.ID, Title: c.Title, CoverURL: c.CoverURL, UpdatedAt: c.UpdatedAt, Editable: c.Editable, Tracks: c.Tracks})
	}
	return cards, nil
}

type fakeYoto struct {
	own       []yoto.OwnCard
	bodies    map[string]yoto.OwnCardBody
	reads     int
	mu        sync.Mutex
	checks    int
	readyAt   int // transcoded on this check
	format    string
	checkErr  error
	failAfter int           // CreateCard fails on this call (1-based); 0 never
	entered   chan struct{} // told when CreateCard is called, if hold is set
	hold      chan struct{} // CreateCard waits until this is closed
	created   []yoto.Card
	nextID    int
}

func (f *fakeYoto) UploadSlot(context.Context) (yoto.UploadSlot, error) {
	return yoto.UploadSlot{ID: "up_1", URL: "https://uploads.example/up_1?sig=x"}, nil
}

func (f *fakeYoto) Transcoded(_ context.Context, id string, loudnorm bool) (yoto.Transcode, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	if f.checkErr != nil {
		return yoto.Transcode{}, false, f.checkErr
	}
	if f.checks < f.readyAt {
		return yoto.Transcode{}, false, nil
	}
	info := yoto.TranscodedInfo{Duration: 61.5, FileSize: 4000, Format: f.format, Channels: json.RawMessage(`1`)}
	return yoto.Transcode{SHA256: "sha_" + id, Info: info}, true, nil
}

func (f *fakeYoto) CreateCard(_ context.Context, card yoto.Card) (string, error) {
	if f.hold != nil {
		f.entered <- struct{}{}
		<-f.hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, card)
	if f.failAfter > 0 && len(f.created) == f.failAfter {
		return "", errors.New("yoto down")
	}
	if card.CardID == "" {
		f.nextID++
		card.CardID = "card" + string(rune('A'-1+f.nextID))
		f.own = append(f.own, yoto.OwnCard{ID: card.CardID})
	}
	if f.bodies == nil {
		f.bodies = map[string]yoto.OwnCardBody{}
	}
	raw, err := json.Marshal(map[string]yoto.Card{"card": card})
	if err != nil {
		return "", err
	}
	f.bodies[card.CardID] = yoto.OwnCardBody{ID: card.CardID, Title: card.Title, Source: raw}
	return card.CardID, nil
}

func (f *fakeYoto) OwnCards(context.Context) ([]yoto.OwnCard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.own, nil
}

func (f *fakeYoto) OwnCardContent(_ context.Context, id string) (yoto.OwnCardBody, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	body, ok := f.bodies[id]
	if !ok {
		return yoto.OwnCardBody{}, errors.New("no such card")
	}
	return body, nil
}

func newTestService(t *testing.T, y *fakeYoto) (*Service, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	s, err := New(Options{Store: store, Yoto: y, Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		Poll: time.Millisecond, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}

func audioItem(title string, seconds float64) builder.Item {
	return builder.Item{Title: title, Audio: &builder.AudioRef{SHA256: "s" + title, Format: "opus", Duration: seconds, FileSize: 10}}
}

func waitUpload(t *testing.T, s *Service, id string) Upload {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if u, _ := s.UploadState(id); u.State != UploadTranscoding {
			return u
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("upload still transcoding")
	return Upload{}
}

func TestUploadWaitsForTranscodeAndKeepsReference(t *testing.T) {
	y := &fakeYoto{readyAt: 3, format: "opus"}
	s, store := newTestService(t, y)
	go s.Run(t.Context())
	u, err := s.Sent("up_1", "03 - Chapter_Three.mp3", true)
	if err != nil || u.State != UploadTranscoding || u.Title != "Chapter Three" {
		t.Fatal(u, err)
	}
	if again, _ := s.Sent("up_1", "other", false); again.State != UploadTranscoding {
		t.Fatal("second send changed a running upload", again)
	}
	got := waitUpload(t, s, "up_1")
	want := builder.AudioRef{SHA256: "sha_up_1", Format: "opus", Channels: "mono", Duration: 61.5, FileSize: 4000, Loudnorm: true}
	if got.State != UploadReady || got.Audio == nil || *got.Audio != want || got.Title != "Chapter Three" {
		t.Fatal(got)
	}
	if len(store.audio) != 1 || store.audio[0].Title != "Chapter Three" || store.audio[0].Source != "upload" {
		t.Fatal(store.audio)
	}
}

func TestUploadFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		y    *fakeYoto
		want string
	}{
		"no format":  {&fakeYoto{readyAt: 1}, FailNoFormat},
		"sign-in":    {&fakeYoto{checkErr: yoto.ErrSignInRequired}, FailSignIn},
		"never":      {&fakeYoto{readyAt: 1 << 30, format: "opus"}, FailTimeout},
		"api errors": {&fakeYoto{checkErr: errors.New("HTTP 500")}, FailTranscodeLost},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newTestService(t, tc.y)
			s.opts.Wait = 20 * time.Millisecond
			go s.Run(t.Context())
			if _, err := s.Sent("up_1", "a", false); err != nil {
				t.Fatal(err)
			}
			if got := waitUpload(t, s, "up_1"); got.State != UploadFailed || got.Error != tc.want {
				t.Fatal(got)
			}
			tc.y.mu.Lock()
			tc.y.checkErr, tc.y.readyAt, tc.y.format = nil, 0, "opus"
			tc.y.mu.Unlock()
			if again, err := s.Sent("up_1", "a", false); err != nil || again.State != UploadTranscoding {
				t.Fatal("a failed upload is not followed again", again, err)
			}
		})
	}
}

func TestSentRefusesBadIDs(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	for _, id := range []string{"", "../x", strings.Repeat("a", 129), "a b"} {
		if _, err := s.Sent(id, "t", false); !errors.Is(err, ErrInvalid) {
			t.Fatal(id, err)
		}
	}
}

func TestPublishMakesEveryCardAndRetriesInPlace(t *testing.T) {
	y := &fakeYoto{failAfter: 2}
	s, store := newTestService(t, y)
	var items []builder.Item // 55 minutes each: five fit on a card of five hours, the sixth starts the next
	for _, title := range []string{"One", "Two", "Three", "Four", "Five", "Six"} {
		items = append(items, audioItem(title, 55*60))
	}
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Long Book", Items: items})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Publish(t.Context(), d.ID, d.Revision)
	if err == nil || len(out.Cards) != 1 || !slices.Equal(out.Draft.Body.Cards, []string{"cardA"}) {
		t.Fatal("first card not kept when the second failed", out, err)
	}
	if store.cards["cardA"] != "Long Book (1 of 2)" {
		t.Fatal(store.cards)
	}
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); !errors.Is(err, ErrConflict) {
		t.Fatal("an old revision published", err)
	}
	y.failAfter = 0
	out, err = s.Publish(t.Context(), d.ID, out.Draft.Revision)
	if err != nil || !slices.Equal(out.Draft.Body.Cards, []string{"cardA", "cardB"}) {
		t.Fatal(out, err)
	}
	if replaced := y.created[2]; replaced.CardID != "cardA" || len(replaced.Content.Chapters) != 5 {
		t.Fatal("retry did not replace the first card", replaced.CardID)
	}
	if second := y.created[3]; second.Title != "Long Book (2 of 2)" || len(second.Content.Chapters) != 1 {
		t.Fatal(second.Title, len(second.Content.Chapters))
	}
}

func TestPublishRefusesDraftWithProblems(t *testing.T) {
	y := &fakeYoto{}
	s, _ := newTestService(t, y)
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Book", Items: []builder.Item{{Title: "One", Upload: "up_1"}}})
	if err != nil {
		t.Fatal(err)
	}
	var problems builder.Problems
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); !errors.As(err, &problems) || problems[0].Code != builder.CodeAudioPending {
		t.Fatal(err)
	}
	if len(y.created) != 0 {
		t.Fatal("card made from a draft with problems")
	}
}

func TestUpdateDraftKeepsMadeCards(t *testing.T) {
	s, store := newTestService(t, &fakeYoto{})
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Book"})
	if err != nil {
		t.Fatal(err)
	}
	d.Body.Cards = []string{"cardA"}
	if d, err = store.UpdateDraft(t.Context(), time.Now(), d); err != nil {
		t.Fatal(err)
	}
	got, err := s.UpdateDraft(t.Context(), d.ID, d.Revision, builder.Draft{Title: "Renamed"})
	if err != nil || got.Body.Title != "Renamed" || !slices.Equal(got.Body.Cards, []string{"cardA"}) {
		t.Fatal(got, err)
	}
	if _, err := s.UpdateDraft(t.Context(), d.ID, d.Revision, builder.Draft{}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.CreateDraft(t.Context(), builder.Draft{Items: make([]builder.Item, MaxItems+1)}); !errors.Is(err, ErrInvalid) {
		t.Fatal("oversized draft saved", err)
	}
}

func TestPartTitle(t *testing.T) {
	if got := PartTitle(" Book ", builder.Part{Number: 1, Of: 1}); got != "Book" {
		t.Fatal(got)
	}
	long := strings.Repeat("é", builder.TitleMax)
	got := PartTitle(long, builder.Part{Number: 2, Of: 12})
	if !strings.HasSuffix(got, " (2 of 12)") || len([]rune(got)) != builder.TitleMax {
		t.Fatal(len([]rune(got)), got)
	}
}
