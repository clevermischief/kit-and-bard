package studio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/webfile"
)

// fakeWeb is the web: a file or a failure for each address.
type fakeWeb struct {
	mu    sync.Mutex
	files map[string]fakeWebFile
	opens []string
}

type fakeWebFile struct {
	name string
	data []byte
	err  error         // Open fails with it
	hold chan struct{} // the body waits here, or for its context, before it ends
	end  error         // the body ends with it in place of EOF
}

func (w *fakeWeb) Valid(address string) bool { return strings.HasPrefix(address, "https://") }

func (w *fakeWeb) Open(ctx context.Context, address string) (*webfile.File, error) {
	w.mu.Lock()
	w.opens = append(w.opens, address)
	file, ok := w.files[address]
	w.mu.Unlock()
	if !ok {
		return nil, webfile.ErrRefused
	}
	if file.err != nil {
		return nil, file.err
	}
	return &webfile.File{Name: file.name, ContentType: "audio/mpeg", Size: int64(len(file.data)), Body: &heldBody{ctx: ctx, Reader: bytes.NewReader(file.data), file: file}}, nil
}

// heldBody gives its bytes, then waits if it is told to, then ends.
type heldBody struct {
	*bytes.Reader
	ctx  context.Context
	file fakeWebFile
}

func (b *heldBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err != io.EOF {
		return n, err
	}
	if b.file.hold != nil {
		select {
		case <-b.file.hold:
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		}
	}
	if b.file.end != nil {
		return 0, b.file.end
	}
	return 0, io.EOF
}

func (b *heldBody) Close() error { return nil }

// fakeKeeper is Studio files: it keeps what it is given, unless it is off, full or broken.
type fakeKeeper struct {
	mu    sync.Mutex
	off   bool
	err   error
	asked int              // how often it was given a file
	kept  map[int64]string // id to "name type bytes"
	data  map[int64][]byte
}

func (k *fakeKeeper) Keeping(context.Context) bool { return !k.off }

func (k *fakeKeeper) KeepAudio(_ context.Context, name, contentType string, r io.Reader) (int64, error) {
	k.mu.Lock()
	k.asked++
	k.mu.Unlock()
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return 0, k.err
	}
	id := int64(len(k.kept) + 1)
	if k.kept == nil {
		k.kept, k.data = map[int64]string{}, map[int64][]byte{}
	}
	k.kept[id], k.data[id] = name+" "+contentType, data
	return id, nil
}

type fetchFixture struct {
	*Service
	web    *fakeWeb
	keeper *fakeKeeper
	logs   *lockedWriter
}

// logged is what the service has logged so far.
func (f *fetchFixture) logged() string {
	f.logs.mu.Lock()
	defer f.logs.mu.Unlock()
	return f.logs.w.String()
}

func newFetchFixture(t *testing.T, files map[string]fakeWebFile) *fetchFixture {
	t.Helper()
	f := &fetchFixture{Service: newCopyFixture(t).Service, web: &fakeWeb{files: files}, keeper: &fakeKeeper{}, logs: &lockedWriter{w: &bytes.Buffer{}}}
	f.opts.Web, f.opts.Keeper = f.web, f.keeper
	f.opts.Logger = slog.New(slog.NewTextHandler(f.logs, nil))
	return f
}

type lockedWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// spooled is what the spool holds: nothing, once every fetch has ended.
func (f *fetchFixture) spooled(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(f.opts.SpoolDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// ended waits for a fetch to end, and fails if it does not within five seconds.
func (f *fetchFixture) ended(t *testing.T, id string) FetchJob {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if job, err := f.FetchJob(id); err != nil {
			t.Fatal(err)
		} else if job.State == FetchReady || job.State == FetchFailed {
			return job
		}
	}
	t.Fatal("the fetch did not end")
	return FetchJob{}
}

const bookAddress = "https://archive.example/download/our-book/Our%20Book.mp3?token=secret-key"

// A file of 70,000 bytes is kept whole under the site's name for it, and the job says its
// name, its size and that all of it arrived. The log names the site and never the rest of
// the address, which may carry a key.
func TestAFetchedFileIsKeptAndSaysHowFar(t *testing.T) {
	data := bytes.Repeat([]byte("book"), 17_500)
	f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "Our Book.mp3", data: data}})
	job, err := f.StartFetch(t.Context(), bookAddress)
	if err != nil || job.State != FetchWaiting || job.ID == "" {
		t.Fatal(job, err)
	}
	go f.Run(t.Context())
	job = f.ended(t, job.ID)
	want := FetchJob{ID: job.ID, State: FetchReady, Name: "Our Book.mp3", Received: 70_000, Total: 70_000, Media: 1}
	if job != want {
		t.Fatalf("%+v, want %+v", job, want)
	}
	f.keeper.mu.Lock()
	defer f.keeper.mu.Unlock()
	if f.keeper.kept[1] != "Our Book.mp3 audio/mpeg" || !bytes.Equal(f.keeper.data[1], data) {
		t.Fatal("kept:", f.keeper.kept, len(f.keeper.data[1]))
	}
	if left := f.spooled(t); len(left) != 0 {
		t.Fatal("left in the spool:", left)
	}
	logged := f.logged()
	if !strings.Contains(logged, "host=archive.example") || !strings.Contains(logged, "bytes=70000") || strings.Contains(logged, "secret-key") || strings.Contains(logged, "our-book") {
		t.Fatal("the log:", logged)
	}
}

// Each way a fetch can fail has its own code, and nothing is kept.
func TestFetchFailuresSayWhy(t *testing.T) {
	start := []byte("the start of a file")
	for name, c := range map[string]struct {
		file   fakeWebFile
		keeper error
		want   string
	}{
		"this server itself":        {fakeWebFile{err: webfile.ErrBlocked}, nil, FetchFailBlocked},
		"a site that says no":       {fakeWebFile{err: webfile.ErrRefused}, nil, FetchFailRefused},
		"a page":                    {fakeWebFile{err: webfile.ErrNotAudio}, nil, FetchFailNotAudio},
		"a file that says too big":  {fakeWebFile{err: webfile.ErrTooBig}, nil, FetchFailTooBig},
		"a radio station":           {fakeWebFile{err: webfile.ErrStream}, nil, FetchFailStream},
		"a site out of reach":       {fakeWebFile{err: webfile.ErrFailed}, nil, FetchFailFailed},
		"a redirect somewhere else": {fakeWebFile{err: webfile.ErrInvalid}, nil, FetchFailInvalid},
		"a file that runs too big":  {fakeWebFile{name: "a.mp3", data: start, end: webfile.ErrTooBig}, nil, FetchFailTooBig},
		"a site that stops sending": {fakeWebFile{name: "a.mp3", data: start, end: webfile.ErrStalled}, nil, FetchFailStalled},
		"files turned off meantime": {fakeWebFile{name: "a.mp3", data: start}, ErrKeepOff, FetchFailOff},
		"no room in the files":      {fakeWebFile{name: "a.mp3", data: start}, ErrKeepFull, FetchFailFull},
		"a disk that will not take": {fakeWebFile{name: "a.mp3", data: start}, errors.New("disk"), FetchFailKeep},
	} {
		f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: c.file})
		f.keeper.err = c.keeper
		ctx, stop := context.WithCancel(t.Context())
		go f.Run(ctx)
		job, err := f.StartFetch(ctx, bookAddress)
		if err != nil {
			t.Fatal(name, err)
		}
		job = f.ended(t, job.ID)
		stop()
		if job.State != FetchFailed || job.Error != c.want || job.Media != 0 || len(f.keeper.kept) != 0 {
			t.Fatalf("%s: %+v kept %v, want %s", name, job, f.keeper.kept, c.want)
		}
		if logged := f.logged(); !strings.Contains(logged, "code="+c.want) || strings.Contains(logged, "secret-key") {
			t.Fatalf("%s: the log: %s", name, logged)
		}
		if left := f.spooled(t); len(left) != 0 {
			t.Fatalf("%s: left in the spool: %v", name, left)
		}
	}
}

// Studio files take one file at a time. A file is given to them only once it has all
// arrived, so a slow site never makes a parent's own files wait; and a fetch that is
// stopped while it arrives leaves nothing in the spool.
func TestAFileArrivesBeforeStudioFilesAreAsked(t *testing.T) {
	hold := make(chan struct{})
	f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "slow.mp3", data: []byte("most of a file"), hold: hold}})
	go f.Run(t.Context())
	job, err := f.StartFetch(t.Context(), bookAddress)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, job.ID, func(j FetchJob) bool { return j.Received == 14 })
	time.Sleep(30 * time.Millisecond)
	f.keeper.mu.Lock()
	asked := f.keeper.asked
	f.keeper.mu.Unlock()
	if asked != 0 {
		t.Fatal("Studio files were given a file that had not all arrived")
	}
	if held := f.spooled(t); len(held) != 1 || held[0] != job.ID {
		t.Fatal("the spool while a file arrives:", held)
	}
	close(hold)
	if job = f.ended(t, job.ID); job.State != FetchReady || job.Media != 1 {
		t.Fatalf("%+v", job)
	}
	f.keeper.mu.Lock()
	kept := string(f.keeper.data[1])
	f.keeper.mu.Unlock()
	if kept != "most of a file" || len(f.spooled(t)) != 0 {
		t.Fatal("kept:", kept, "spool:", f.spooled(t))
	}

	// Stopped while it arrives: nothing is kept, and nothing is left.
	f = newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "slow.mp3", data: []byte("part"), hold: make(chan struct{})}})
	go f.Run(t.Context())
	if job, err = f.StartFetch(t.Context(), bookAddress); err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, job.ID, func(j FetchJob) bool { return j.Received == 4 })
	if _, err := f.CancelFetch(job.ID); err != nil {
		t.Fatal(err)
	}
	job = f.ended(t, job.ID)
	f.keeper.mu.Lock()
	asked = f.keeper.asked
	f.keeper.mu.Unlock()
	if job.Error != FetchFailCancelled || len(f.spooled(t)) != 0 || asked != 0 {
		t.Fatalf("%+v spool %v asked %d", job, f.spooled(t), asked)
	}
}

// With nowhere for a file to arrive, fetching is not offered.
func TestFetchingNeedsSomewhereForAFileToArrive(t *testing.T) {
	f := newFetchFixture(t, nil)
	f.opts.SpoolDir = ""
	if f.FetchOffered(t.Context()) {
		t.Fatal("offered with no spool")
	}
	if _, err := f.StartFetch(t.Context(), bookAddress); !errors.Is(err, ErrNoFetch) {
		t.Fatal(err)
	}
}

// One file arrives at a time. A second fetch waits, and stopped while it waits it never
// asks its site. The first, stopped while it arrives, is left and nothing of it is kept.
func TestOneFetchArrivesAtATimeAndCanBeStopped(t *testing.T) {
	const second = "https://archive.example/second.mp3"
	hold := make(chan struct{})
	f := newFetchFixture(t, map[string]fakeWebFile{
		bookAddress: {name: "first.mp3", data: []byte("some of it"), hold: hold},
		second:      {name: "second.mp3", data: []byte("all of it")},
	})
	go f.Run(t.Context())
	first, err := f.StartFetch(t.Context(), bookAddress)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, first.ID, func(j FetchJob) bool { return j.State == FetchFetching && j.Received == 10 && j.Total == 10 })
	waiting, err := f.StartFetch(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if job, _ := f.FetchJob(waiting.ID); job.State != FetchWaiting {
		t.Fatalf("the second fetch did not wait: %+v", job)
	}
	if _, err := f.CancelFetch(waiting.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.CancelFetch(first.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first.ID, waiting.ID} {
		if job := f.ended(t, id); job.State != FetchFailed || job.Error != FetchFailCancelled || job.Media != 0 {
			t.Fatalf("%+v", job)
		}
	}
	f.web.mu.Lock()
	defer f.web.mu.Unlock()
	if len(f.web.opens) != 1 || f.web.opens[0] != bookAddress || len(f.keeper.kept) != 0 {
		t.Fatal("asked:", f.web.opens, "kept:", f.keeper.kept)
	}
}

func (f *fetchFixture) waitFor(t *testing.T, id string, ok func(FetchJob) bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if job, err := f.FetchJob(id); err == nil && ok(job) {
			return
		}
	}
	job, err := f.FetchJob(id)
	t.Fatalf("the fetch never got there: %+v %v", job, err)
}

// A fetch that takes longer than a fetch may is left.
func TestAFetchThatTakesTooLongIsLeft(t *testing.T) {
	f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "slow.mp3", data: []byte("a little"), hold: make(chan struct{})}})
	f.opts.FetchWait = 60 * time.Millisecond
	go f.Run(t.Context())
	job, err := f.StartFetch(t.Context(), bookAddress)
	if err != nil {
		t.Fatal(err)
	}
	if job = f.ended(t, job.ID); job.Error != FetchFailStalled || len(f.keeper.kept) != 0 {
		t.Fatalf("%+v", job)
	}
}

// Fetching is offered only while Studio files are kept, and a request is checked before
// anything is asked: an address that is not one, more fetches than are followed, and a
// fetch nobody knows.
func TestFetchRequestsAreChecked(t *testing.T) {
	f := newFetchFixture(t, nil)
	if !f.FetchOffered(t.Context()) {
		t.Fatal("not offered with a web and files that are kept")
	}
	if _, err := f.StartFetch(t.Context(), "ftp://archive.example/a.mp3"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := f.StartFetch(t.Context(), "https://archive.example/"+strings.Repeat("a", 2100)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := f.FetchJob("nobody"); !errors.Is(err, ErrFetchUnknown) {
		t.Fatal(err)
	}
	if _, err := f.CancelFetch("nobody"); !errors.Is(err, ErrFetchUnknown) {
		t.Fatal(err)
	}
	for range maxFetches { // Run is not running, so each waits
		if _, err := f.StartFetch(t.Context(), bookAddress); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.StartFetch(t.Context(), bookAddress); !errors.Is(err, ErrFetchBusy) {
		t.Fatal("a fifth fetch:", err)
	}
	f.keeper.off = true
	if f.FetchOffered(t.Context()) {
		t.Fatal("offered while files are turned off")
	}
	if _, err := f.StartFetch(t.Context(), bookAddress); !errors.Is(err, ErrNoFetch) {
		t.Fatal(err)
	}
	f.keeper.off, f.opts.Web = false, nil
	if f.FetchOffered(t.Context()) {
		t.Fatal("offered with no way to fetch")
	}
	if len(f.web.opens) != 0 {
		t.Fatal("a site was asked:", f.web.opens)
	}
}

// While files are being fetched and waited for, no more than four are followed: a fifth
// is refused until one ends.
func TestOnlySoManyFetchesAreFollowedAtOnce(t *testing.T) {
	hold := make(chan struct{})
	f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "slow.mp3", data: []byte("some"), hold: hold}})
	go f.Run(t.Context())
	first, err := f.StartFetch(t.Context(), bookAddress)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, first.ID, func(j FetchJob) bool { return j.State == FetchFetching && j.Received == 4 })
	for range maxFetches - 1 {
		if _, err := f.StartFetch(t.Context(), bookAddress); err != nil {
			t.Fatal(err)
		}
	}
	// Run has taken each off its list by now or soon will; either way all four are unfinished.
	time.Sleep(30 * time.Millisecond)
	if _, err := f.StartFetch(t.Context(), bookAddress); !errors.Is(err, ErrFetchBusy) {
		t.Fatal("a fifth fetch while four are unfinished:", err)
	}
	close(hold)
	f.ended(t, first.ID)
}

// A fetch stopped before its turn came never asks its site.
func TestAFetchStoppedBeforeItStartsAsksNothing(t *testing.T) {
	f := newFetchFixture(t, map[string]fakeWebFile{bookAddress: {name: "a.mp3", data: []byte("all of it")}})
	job, err := f.StartFetch(t.Context(), bookAddress) // Run is not running yet
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.CancelFetch(job.ID); err != nil {
		t.Fatal(err)
	}
	go f.Run(t.Context())
	if job = f.ended(t, job.ID); job.State != FetchFailed || job.Error != FetchFailCancelled {
		t.Fatalf("%+v", job)
	}
	f.web.mu.Lock()
	defer f.web.mu.Unlock()
	if len(f.web.opens) != 0 || len(f.keeper.kept) != 0 {
		t.Fatal("asked:", f.web.opens, "kept:", f.keeper.kept)
	}
}
