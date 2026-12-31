package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// The pinned copies of the files feature and listening-reports profile. A new copy is taken up on purpose, in both places, as the catalog's is.
const (
	filesExamplesSHA256   = "1614f87a447456b8e8de9315e95609e7ded54a5f321416810d74eb8e0a144138"
	reportExamplesSHA256  = "fa745d65ad76bc1b779003c509842209e98008417dc9c5e56b5d0dbfa9df9a84"
	catalogOnlyKey        = "catalog-only-key"
	filesExamplesPath     = "testdata/media-catalog/files.examples.json"
	reportExamplesPath    = "testdata/listening-reports/examples.json"
	docsFilesExamplesPath = "../../docs/contracts/media-catalog/files.examples.json"
	docsReportsPath       = "../../docs/contracts/listening-reports/examples.json"
)

func exampleFile(t *testing.T, path, profile string) []exchange {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Profile   string     `json:"profile"`
		Major     int        `json:"major"`
		Exchanges []exchange `json:"exchanges"`
	}
	if err := json.Unmarshal(raw, &file); err != nil || file.Profile != profile || file.Major != 1 || len(file.Exchanges) == 0 {
		t.Fatal(path, "is not", profile, "major 1", err)
	}
	return file.Exchanges
}

func filesExamples(t *testing.T) []exchange { return exampleFile(t, filesExamplesPath, catalogProfile) }

func reportExamples(t *testing.T) []exchange {
	return exampleFile(t, reportExamplesPath, reportsProfile)
}

func TestFilesAndReportsContractCopiesAreThePinnedOnes(t *testing.T) {
	for path, want := range map[string]string{filesExamplesPath: filesExamplesSHA256, docsFilesExamplesPath: filesExamplesSHA256,
		reportExamplesPath: reportExamplesSHA256, docsReportsPath: reportExamplesSHA256} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != want {
			t.Fatalf("%s changed (%s): take up the new contract on purpose, in both copies", path, hex.EncodeToString(sum[:]))
		}
	}
}

// refusalReads fails unless a refusal has the contract's shape and is read as what it says:
// files that are unavailable with a Retry-After are on their way.
func refusalReads(t *testing.T, e exchange, files bool) {
	t.Helper()
	var refusal wireRefusal
	strict(t, e.Name, e.Response.Body, &refusal)
	want := map[string]string{"invalid": FailRefused, "not_granted": FailGrant, "files_unavailable": FailFiles, "listener_unavailable": FailListener,
		"range_not_satisfiable": FailAnswer}[refusal.Error]
	wait, got := retryAfter(e.Response.Headers["Retry-After"]), statusFailure(e.Response.Status)
	if wait > 0 {
		want = FailPreparing
	}
	if files {
		got = failureCode(filesFailure(Failure{Code: got, Wait: wait}))
	}
	if got != want {
		t.Fatalf("%s: status %d with %q is read as %q", e.Name, e.Response.Status, refusal.Error, got)
	}
}

func TestEveryFilesAndReportExampleParsesWithTheClientTypes(t *testing.T) {
	for _, e := range append(filesExamples(t), reportExamples(t)...) {
		path, _, _ := strings.Cut(e.Request.Path, "?")
		files := strings.Contains(path, "/files")
		if len(e.Request.Body) > 0 {
			strict(t, e.Name+" request", e.Request.Body, &wireReport{})
		}
		switch {
		case e.Response.Status < 200 || e.Response.Status > 299:
			refusalReads(t, e, files)
		case e.Response.BodyBytes > 0:
			if e.Response.Headers["Content-Type"] != "audio/mpeg" {
				t.Fatal(e.Name, e.Response.Headers)
			}
		case path == "/connection":
			strict(t, e.Name, e.Response.Body, &wireConnection{})
		case path == "/sources":
			strict(t, e.Name, e.Response.Body, &wireSources{})
		case files:
			strict(t, e.Name, e.Response.Body, &wireFiles{})
		case strings.HasSuffix(path, "/listening"):
			strict(t, e.Name, e.Response.Body, &wireAccepted{})
		case strings.HasPrefix(path, "/items/"):
			strict(t, e.Name, e.Response.Body, &wireItem{})
		default:
			t.Fatalf("%s: no client type reads %s %s", e.Name, e.Request.Method, e.Request.Path)
		}
	}
}

// filesStandIn answers the files and reports examples first, then the catalog's.
func filesStandIn(t *testing.T) *standIn {
	t.Helper()
	return newStandInOf(t, append(append(filesExamples(t), reportExamples(t)...), examples(t)...))
}

func TestTheConnectionSaysWhatTheKeyMayCopyAndReport(t *testing.T) {
	s, f := filesStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	same(t, "connection", nil, []any{connection.Features, connection.Grants, connection.Reports},
		[]any{[]string{"covers", "listeners", "per-part", "files"}, []string{"catalog", "files", "listening"}, true})
	sources, err := f.Sources(t.Context(), connection.ID)
	same(t, "sources", err, sources, []Source{{ID: "shelf", Name: "Home bookshelf", Kinds: []string{"audiobook"}, Files: true}})
	item, err := f.Item(t.Context(), connection.ID, "item-17")
	same(t, "title", err, []any{item.Files, len(item.Parts)}, []any{true, 3})
}

func TestFilesAndTheirBytesAreReadAsTheExamplesShow(t *testing.T) {
	s, f := filesStandIn(t), newFixture(t)
	id, ctx := f.connect(t, s).ID, t.Context()
	files, err := f.TitleFiles(ctx, id, "item-17", "")
	same(t, "files", err, files, Files{Files: []File{
		{ID: "f1", Number: 1, ContentType: "audio/mpeg", Size: 28985600, Seconds: 1811.6, Start: 0, ETag: `"e1"`},
		{ID: "f2", Number: 2, ContentType: "audio/mpeg", Size: 57600000, Seconds: 3600, Start: 1811.6, ETag: `"e2"`}},
		Chapters: []Chapter{{Number: 1, Title: "Opening Credits", Start: 0, Seconds: 11.6}, {Number: 2, Title: "Chapter 1", Start: 11.6, Seconds: 1800},
			{Number: 3, Title: "Chapter 2", Start: 1811.6, Seconds: 3600}}})
	body, err := f.OpenFile(ctx, id, "item-17", "f1", "")
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, body)
	_ = body.Close()
	same(t, "file", err, []any{n, body.Length, body.ContentType, body.ETag}, []any{int64(28985600), int64(28985600), "audio/mpeg", `"e1"`})
	if _, err := f.TitleFiles(ctx, id, "item-18", ""); !failed(err, FailFiles) {
		t.Fatal(err)
	}
	if logs := f.logs.String(); strings.Contains(logs, "may not download") || strings.Contains(logs, s.URL) {
		t.Fatal("the service's words or address reached the log:", logs)
	}
}

func TestFileListsOutsideTheContractAreRefused(t *testing.T) {
	good := wireFile{ID: "f1", Number: 1, ContentType: "audio/mpeg", SizeBytes: 10, DurationSeconds: 5, ETag: `"e"`}
	for name, change := range map[string]func(*wireFile){
		"not audio": func(w *wireFile) { w.ContentType = "text/html" }, "numbered wrong": func(w *wireFile) { w.Number = 2 },
		"no size": func(w *wireFile) { w.SizeBytes = 0 }, "no tag": func(w *wireFile) { w.ETag = "" }, "a gap": func(w *wireFile) { w.StartSeconds = 30 },
		"bad id": func(w *wireFile) { w.ID = "../x" },
	} {
		w := good
		change(&w)
		if _, err := filesFrom(wireFiles{Files: []wireFile{w}}); !failed(err, FailAnswer) {
			t.Fatal(name, err)
		}
	}
	got, err := filesFrom(wireFiles{Files: []wireFile{good}, Chapters: []wireChapter{{Number: 2, StartSeconds: 3, DurationSeconds: 2}, {Number: 1, DurationSeconds: 3},
		{Number: 9, StartSeconds: 99, DurationSeconds: 1}}})
	if err != nil || len(got.Chapters) != 2 || got.Chapters[0].Number != 1 {
		t.Fatal("chapters are kept in order and those outside the title left out", got, err)
	}
}

func TestAKeyWithoutTheGrantIsNotAskedAndIsRefused(t *testing.T) {
	s, f := filesStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	row := f.repo.rows[connection.ID]
	row.Grants, row.Reports = []string{"catalog"}, false
	f.repo.rows[connection.ID] = row
	before := len(s.requests())
	if _, err := f.TitleFiles(t.Context(), connection.ID, "item-17", ""); !failed(err, FailGrant) {
		t.Fatal(err)
	}
	if err := f.ReportListening(t.Context(), connection.ID, "item-17", ListeningReport{ID: "rep-1"}); !failed(err, FailGrant) {
		t.Fatal(err)
	}
	if len(s.requests()) != before {
		t.Fatal("a call was made without the grant")
	}
	// A key the service itself refuses: 403 from the service.
	c, at := testCatalog(), testTarget(t, s.base(), catalogOnlyKey)
	if _, err := c.files(t.Context(), at, "item-17", ""); !failed(err, FailGrant) {
		t.Fatal(err)
	}
	report := ListeningReport{ID: "rep-0005", Listener: "listener-1", Started: time.Date(2026, 12, 5, 18, 2, 11, 0, time.UTC),
		Ended: time.Date(2026, 12, 5, 18, 10, 0, 0, time.UTC), To: 469, Heard: 469}
	if err := c.report(t.Context(), at, "item-17", report); !failed(err, FailGrant) {
		t.Fatal(err)
	}
}

func TestReportsAreSentAsTheExamplesShow(t *testing.T) {
	s, f := filesStandIn(t), newFixture(t)
	id, ctx := f.connect(t, s).ID, t.Context()
	at := func(text string) time.Time {
		parsed, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	heard := ListeningReport{ID: "rep-0001", Listener: "listener-1", Started: at("2026-12-05T18:02:11Z"), Ended: at("2026-12-05T18:31:40Z"),
		From: 11.6, To: 1781.1, Heard: 1769.5}
	if err := f.ReportListening(ctx, id, "item-17", heard); err != nil {
		t.Fatal(err)
	}
	inferred := ListeningReport{ID: "rep-0002", Listener: "listener-1", Started: at("2026-12-06T09:00:00Z"), Ended: at("2026-12-06T10:00:00Z"),
		From: 1811.6, To: 5411.6, Heard: 3600, FinishedParts: []int{3}, Finished: true, Inferred: true}
	if err := f.ReportListening(ctx, id, "item-17", inferred); err != nil {
		t.Fatal(err)
	}
	unknown := ListeningReport{ID: "rep-0003", Listener: "listener-9", Started: at("2026-12-05T18:02:11Z"), Ended: at("2026-12-05T18:10:00Z"), To: 469, Heard: 469}
	if err := f.ReportListening(ctx, id, "item-17", unknown); !failed(err, FailListener) {
		t.Fatal(err)
	}
	before := len(s.requests())
	backwards := ListeningReport{ID: "rep-0004", Listener: "listener-1", Started: at("2026-12-05T18:10:00Z"), Ended: at("2026-12-05T18:02:11Z"), To: 10, Heard: 10}
	if err := f.ReportListening(ctx, id, "item-17", backwards); err != ErrInvalid || len(s.requests()) != before {
		t.Fatal("a report with its times out of order was sent", err)
	}
}
