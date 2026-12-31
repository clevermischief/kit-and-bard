package server

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
	"kitandbard/internal/services"
	"kitandbard/internal/studio"
)

// copyingBuilder is the fake builder with copying.
type copyingBuilder struct {
	fakeBuilder
	started studio.CopyRequest
	retried []string
}

func (c *copyingBuilder) Plan(_ context.Context, service int64, item, layout string, target int) (studio.Plan, error) {
	switch {
	case item == "item-18":
		return studio.Plan{}, services.Failure{Code: services.FailFiles}
	case item == "item-19":
		return studio.Plan{}, services.Failure{Code: services.FailPreparing, Wait: 3 * time.Second, Progress: services.Progress{Downloading: true, Received: 5, Total: 9}}
	case layout == audiocut.LayoutWhole:
		return studio.Plan{}, studio.ErrNeedsFFmpeg
	case service != 1 || layout != audiocut.LayoutChunks || target != 1200:
		return studio.Plan{}, studio.ErrInvalid
	}
	return studio.Plan{Layout: layout, Pieces: []audiocut.Piece{{ID: "ck-2", Number: 2, Title: "Chapter 2", Parts: []int{3}, OfPart: [2]int{1, 3},
		Start: 1811.6, Seconds: 1187.2, ETag: `"c2"`, Segments: []audiocut.Segment{{File: "f2", To: 1187.2}}}}}, nil
}

func (c *copyingBuilder) StartCopy(req studio.CopyRequest) (studio.CopyJob, error) {
	c.started = req
	return studio.CopyJob{ID: "job1", Service: req.Service, Item: req.Item, Pieces: []studio.CopyPiece{{ID: "pc-1", Number: 1, State: studio.PieceWaiting}}}, nil
}

func (c *copyingBuilder) CopyState(id string) (studio.CopyJob, error) {
	if id != "job1" {
		return studio.CopyJob{}, studio.ErrCopyUnknown
	}
	audio := builder.AudioRef{SHA256: strings.Repeat("a", 64), Format: "mp3", Duration: 11.6}
	return studio.CopyJob{ID: id, Pieces: []studio.CopyPiece{{ID: "pc-1", Number: 1, State: studio.PieceReady, Audio: &audio}}}, nil
}

func (c *copyingBuilder) RetryCopy(id string, pieces []string) (studio.CopyJob, error) {
	c.retried = pieces
	return c.CopyState(id)
}

func (c *copyingBuilder) CancelCopy(id string) (studio.CopyJob, error) { return c.CopyState(id) }

func TestBuilderCopyRoutes(t *testing.T) {
	source := &copyingBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/copies/plan?service=1&item=item-17&layout=chunks&target=1200", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"of_part":[1,3]`) || !strings.Contains(w.Body.String(), `"start":1811.6`) || strings.Contains(w.Body.String(), "etag") || strings.Contains(w.Body.String(), "f2") {
		t.Fatal("plan", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/copies/plan?service=1&item=item-17&layout=whole", ""); w.Code != 409 || !strings.Contains(w.Body.String(), "copy_needs_ffmpeg") {
		t.Fatal("a title that needs FFmpeg", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/copies/plan?service=1&item=item-18&layout=parts", ""); w.Code != 502 || !strings.Contains(w.Body.String(), "service_files_unavailable") {
		t.Fatal("title that cannot be copied", w.Code, w.Body)
	}
	w = f.request(t, "GET", "/api/v1/builder/copies/plan?service=1&item=item-19&layout=parts", "")
	if w.Code != 409 || w.Header().Get("Retry-After") != "3" || strings.TrimSpace(w.Body.String()) != `{"error":"service_files_preparing","progress":{"state":"downloading","ahead":0,"received":5,"total":9}}` {
		t.Fatal("title the service is still getting", w.Code, w.Header(), w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/copies/plan?service=x&item=item-17&layout=parts", ""); w.Code != 400 {
		t.Fatal("bad service id", w.Code)
	}
}

func TestBuilderCopyJobRoutes(t *testing.T) {
	source := &copyingBuilder{}
	f := builderFixture(t, source)
	body := `{"service":1,"item":"item-17","layout":"parts","target":0,"loudnorm":true,"pieces":["pc-1"]}`
	if w := f.request(t, "POST", "/api/v1/builder/copies", body); w.Code != 202 || !source.started.Loudnorm || source.started.Pieces[0] != "pc-1" {
		t.Fatal("start", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/copies/job1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"ready"`) {
		t.Fatal("state", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/copies/job2", ""); w.Code != 404 || !strings.Contains(w.Body.String(), "copy_unknown") {
		t.Fatal("unknown job", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/copies/job1/retry", `{"pieces":["pc-1"]}`); w.Code != 202 || source.retried[0] != "pc-1" {
		t.Fatal("retry", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/builder/copies/job1/cancel", `{}`); w.Code != 200 {
		t.Fatal("cancel", w.Code, w.Body)
	}
	plain := builderFixture(t, &fakeBuilder{})
	if w := plain.request(t, "GET", "/api/v1/builder/copies/job1", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "copy_unavailable") {
		t.Fatal("a builder without copying", w.Code, w.Body)
	}
}

// keptBuilder is the fake builder that also makes kept files fit.
type keptBuilder struct {
	copyingBuilder
	off        bool
	notKeeping bool // the parent turned keeping off in Settings
	sampled    []int
	// What a book with its own chapter marks adds to its plan.
	chapters int
	title    string
	parts    []int
	ofPart   [2]int
}

func (k *keptBuilder) Fitting() bool { return !k.off }

func (k *keptBuilder) FitOffered(context.Context) bool { return !k.off && !k.notKeeping }

func (k *keptBuilder) PlanKept(_ context.Context, media int64, layout string, target, tempo int) (studio.KeptPlan, error) {
	switch {
	case media == 8:
		return studio.KeptPlan{}, studio.ErrKeptGone
	case media == 9:
		return studio.KeptPlan{}, studio.ErrNotAudio
	case media == 10:
		return studio.KeptPlan{}, context.DeadlineExceeded
	case k.off:
		return studio.KeptPlan{}, studio.ErrNoFit
	case media != 7 || layout != audiocut.LayoutParts || target != 0 || tempo != 125:
		return studio.KeptPlan{}, studio.ErrInvalid
	}
	return studio.KeptPlan{Name: "Our Book.m4a", Seconds: 12000, Bytes: 96 << 20, Layout: layout, Tempo: tempo, Chapters: k.chapters,
		Pieces: []audiocut.Piece{{ID: "pc-1", Number: 1, Title: k.title, Parts: k.parts, Start: 0, Seconds: 4000, Bytes: 76800000},
			{ID: "pc-2", Number: 2, Title: k.title, Parts: k.parts, OfPart: k.ofPart, Start: 4000, Seconds: 4000, Bytes: 76800000}}}, nil
}

func (k *keptBuilder) SampleKept(_ context.Context, media int64, at float64, tempo int) ([]byte, error) {
	if media != 7 {
		return nil, studio.ErrKeptGone
	}
	k.sampled = []int{int(at), tempo}
	return []byte{0xff, 0xfb, 0x90, 0x00}, nil
}

// A kept file's plan says how long each piece plays for: 4000 s of the file a quarter faster
// is 3200 s. What cannot be laid out says why.
func TestBuilderKeptRoutes(t *testing.T) {
	source := &keptBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts&tempo=125", "")
	for _, want := range []string{`"name":"Our Book.m4a"`, `"seconds":12000`, `"tempo":125`, `"id":"pc-2"`, `"start":4000`, `"seconds":4000`, `"plays":3200`, `"bytes":76800000`} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("plan: %d %s, want %s", w.Code, w.Body, want)
		}
	}
	for path, want := range map[string]string{
		"/api/v1/builder/kept/8/plan?layout=parts":            `404 "error":"kept_not_found"`,
		"/api/v1/builder/kept/9/plan?layout=parts":            `422 "error":"kept_not_audio"`,
		"/api/v1/builder/kept/10/plan?layout=parts":           `503 "error":"fit_busy"`,
		"/api/v1/builder/kept/7/plan?layout=parts&tempo=fast": `400 "error":"invalid_builder_request"`,
		"/api/v1/builder/kept/7/plan?layout=parts&tempo=-5":   `400 "error":"invalid_builder_request"`,
		"/api/v1/builder/kept/0/plan?layout=parts":            `400 "error":"invalid_builder_request"`,
		"/api/v1/builder/kept/x/sample":                       `400 "error":"invalid_builder_request"`,
		"/api/v1/builder/kept/8/sample":                       `404 "error":"kept_not_found"`,
	} {
		code, body, _ := strings.Cut(want, " ")
		if w := f.request(t, "GET", path, ""); strconv.Itoa(w.Code) != code || !strings.Contains(w.Body.String(), body) {
			t.Fatalf("%s: %d %s, want %s", path, w.Code, w.Body, want)
		}
	}
}

// A book's own chapters reach the page: how many the file marks, each piece's chapter title,
// the chapters it holds, and which of how many pieces of one long chapter it is. A file with
// no marks sends none of that, as empty lists and not as nothing.
func TestBuilderKeptPlanCarriesABooksChapters(t *testing.T) {
	source := &keptBuilder{chapters: 3, title: "Chapter 2", parts: []int{2}, ofPart: [2]int{2, 2}}
	f := builderFixture(t, source)
	var plan BuilderKeptPlan
	w := f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts&tempo=125", "")
	if err := json.Unmarshal(w.Body.Bytes(), &plan); w.Code != 200 || err != nil || plan.Chapters != 3 || len(plan.Pieces) != 2 {
		t.Fatal(w.Code, w.Body, err)
	}
	first, second := plan.Pieces[0], plan.Pieces[1]
	if first.Title != "Chapter 2" || !slices.Equal(first.Parts, []int{2}) || len(first.OfPart) != 0 || !slices.Equal(second.OfPart, []int{2, 2}) {
		t.Fatalf("%+v", plan.Pieces)
	}
	*source = keptBuilder{}
	w = f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts&tempo=125", "")
	for _, want := range []string{`"chapters":0`, `"title":""`, `"parts":[]`, `"of_part":[]`} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("plan: %d %s, want %s", w.Code, w.Body, want)
		}
	}
}

// A sample is MP3 that is never cached; a kept file's job is started with the file and the
// speed and no service; and the draft list says whether the server offers any of it.
func TestBuilderKeptSampleAndJob(t *testing.T) {
	source := &keptBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/kept/7/sample?at=600&tempo=110", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "audio/mpeg" || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() != 4 || source.sampled[0] != 600 || source.sampled[1] != 110 {
		t.Fatal(w.Code, w.Header(), w.Body.Len(), source.sampled)
	}
	w = f.request(t, "POST", "/api/v1/builder/copies", `{"media":7,"tempo":125,"layout":"parts","target":0,"loudnorm":false,"pieces":["pc-1","pc-2"]}`)
	if w.Code != 202 || source.started.Media != 7 || source.started.Tempo != 125 || source.started.Service != 0 || len(source.started.Pieces) != 2 {
		t.Fatal(w.Code, w.Body, source.started)
	}
}

// The draft list says whether the server can make kept files fit, and one that cannot
// answers so when asked to.
func TestBuilderSaysWhetherKeptFilesCanBeMadeToFit(t *testing.T) {
	source := &keptBuilder{}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/drafts", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"fitting":true`) {
		t.Fatal(w.Code, w.Body)
	}
	// Keeping turned off in Settings: a new file is not offered, a kept one is still laid out.
	source.notKeeping = true
	if w = f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fitting":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w = f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts&tempo=125", ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	source.off, source.notKeeping = true, false
	if w = f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fitting":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w = f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts&tempo=125", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "fit_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
}

// A builder with no way to make kept files fit says so, and its drafts do not offer it.
func TestBuilderKeptRoutesWithoutFitting(t *testing.T) {
	f := builderFixture(t, &copyingBuilder{})
	if w := f.request(t, "GET", "/api/v1/builder/kept/7/plan?layout=parts", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "fit_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/drafts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"fitting":false`) {
		t.Fatal(w.Code, w.Body)
	}
}
