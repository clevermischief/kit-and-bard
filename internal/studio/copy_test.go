package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/services"
	"kitandbard/internal/yoto"
)

// copyStore adds the copy origins to the fake store.
func (f *fakeStore) SaveCopied(_ context.Context, c Copied) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copied = append(f.copied, c)
	return nil
}

func (f *fakeStore) CopiedPiece(_ context.Context, key CopyKey) (Copied, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.copied {
		if (CopyKey{Service: c.Service, Item: c.Item, Piece: c.Piece, ETag: c.ETag, Loudnorm: c.Audio.Loudnorm}) == key {
			return c, true, nil
		}
	}
	return Copied{}, false, nil
}

func (f *fakeStore) SaveMade(_ context.Context, m Made) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.made == nil {
		f.made = map[string]Made{}
	}
	f.made[m.Audio] = m
	return nil
}

func (f *fakeStore) MadeByAudio(_ context.Context, sha256 string) (Made, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.made[sha256]
	return m, ok, nil
}

// slotYoto hands out a new upload slot each time, as Yoto does.
type slotYoto struct {
	*fakeYoto
	slots int
	smu   sync.Mutex
}

func (y *slotYoto) UploadSlot(context.Context) (yoto.UploadSlot, error) {
	y.smu.Lock()
	defer y.smu.Unlock()
	y.slots++
	id := fmt.Sprintf("up_%d", y.slots)
	return yoto.UploadSlot{ID: id, URL: "https://uploads.example/" + id + "?sig=x"}, nil
}

// fakeFiles is a connected service with one title of three MP3 originals, one per part.
type fakeFiles struct {
	mu      sync.Mutex
	files   []services.File
	data    map[string][]byte
	length  map[string]int64  // a stated length that differs from the data
	etag    map[string]string // a tag the bytes come with that differs from the list's
	listErr error
	openErr error
	opens   int
	open    int // originals being read now
	most    int // the most read at once
	hold    chan struct{}
	late    bool // an original held back arrives even after its copy was cancelled
}

func newFakeFiles() *fakeFiles {
	f := &fakeFiles{data: map[string][]byte{}, length: map[string]int64{}, etag: map[string]string{}}
	start := 0.0
	for i, seconds := range []float64{11.6, 1800, 3600} {
		id := fmt.Sprintf("f%d", i+1)
		f.data[id] = bytes.Repeat([]byte{byte(i + 1)}, 100*(i+1))
		f.files = append(f.files, services.File{ID: id, Number: i + 1, ContentType: "audio/mpeg", Size: int64(100 * (i + 1)), Seconds: seconds, Start: start, ETag: fmt.Sprintf(`"e%d"`, i+1)})
		start += seconds
	}
	return f
}

func (f *fakeFiles) TitleFiles(context.Context, int64, string, string) (services.Files, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return services.Files{Files: append([]services.File(nil), f.files...)}, f.listErr
}

type countedBody struct {
	io.Reader
	done func()
}

func (b countedBody) Close() error { b.done(); return nil }

func (f *fakeFiles) OpenFile(ctx context.Context, _ int64, _, file, _ string) (services.FileBody, error) {
	f.mu.Lock()
	f.opens++
	f.open++
	f.most = max(f.most, f.open)
	hold, late, err := f.hold, f.late, f.openErr
	data, length, etag := f.data[file], f.length[file], f.etag[file]
	f.mu.Unlock()
	done := func() { f.mu.Lock(); f.open--; f.mu.Unlock() }
	if late {
		<-hold
	} else if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
		}
	}
	if err != nil {
		done()
		return services.FileBody{}, err
	}
	if length == 0 {
		length = int64(len(data))
	}
	if etag == "" {
		etag = fmt.Sprintf(`"e%s"`, file[1:])
	}
	return services.FileBody{ReadCloser: countedBody{bytes.NewReader(data), done}, ContentType: "audio/mpeg", Length: length, ETag: etag}, nil
}

type fakePutter struct {
	mu    sync.Mutex
	puts  []string // content type and size of each file taken
	fails int      // the next this many PUTs fail
}

func (p *fakePutter) PutAudio(_ context.Context, slot yoto.UploadSlot, f yoto.AudioFile) error {
	data, err := io.ReadAll(f.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil || int64(len(data)) != f.Size {
		return errors.New("short upload")
	}
	if p.fails > 0 {
		p.fails--
		return errors.New("HTTP 503")
	}
	p.puts = append(p.puts, fmt.Sprintf("%s %s %d", slot.ID, f.ContentType, f.Size))
	return nil
}

type copyFixture struct {
	*Service
	store  *fakeStore
	files  *fakeFiles
	putter *fakePutter
	spool  string
	free   int64
}

func newCopyFixture(t *testing.T) *copyFixture {
	t.Helper()
	f := &copyFixture{store: newFakeStore(), files: newFakeFiles(), putter: &fakePutter{}, spool: filepath.Join(t.TempDir(), "copy-spool"), free: 1 << 40}
	s, err := New(Options{Store: f.store, Yoto: &slotYoto{fakeYoto: &fakeYoto{format: "mp3"}}, Files: f.files, Putter: f.putter, SpoolDir: f.spool,
		FreeSpace: func(string) (int64, bool) { return f.free, true }, Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		Poll: time.Millisecond, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	f.Service = s
	return f
}

// ids are the planned pieces of the title, one per original.
func (f *copyFixture) ids(t *testing.T) []string {
	t.Helper()
	plan, err := f.Plan(t.Context(), 1, "item-17", audiocut.LayoutParts, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range plan.Pieces {
		ids = append(ids, p.ID)
	}
	return ids
}

func (f *copyFixture) start(t *testing.T, pieces ...string) CopyJob {
	t.Helper()
	job, err := f.StartCopy(CopyRequest{Service: 1, Item: "item-17", Layout: audiocut.LayoutParts, Pieces: pieces})
	if err != nil {
		t.Fatal(err)
	}
	return job
}

// settled waits until no piece of a job is under way.
func (f *copyFixture) settled(t *testing.T, id string) CopyJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job, err := f.CopyState(id)
		if err != nil {
			t.Fatal(err)
		}
		busy := false
		for _, p := range job.Pieces {
			busy = busy || (p.State != PieceReady && p.State != PieceFailed)
		}
		if !busy {
			return job
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("copy still under way")
	return CopyJob{}
}

func spoolFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files
}

func TestCopyFetchesEachOriginalSendsItAndKeepsWhereItCameFrom(t *testing.T) {
	f := newCopyFixture(t)
	go f.Run(t.Context())
	ids := f.ids(t)
	job := f.settled(t, f.start(t, ids...).ID)
	for i, p := range job.Pieces {
		if p.State != PieceReady || p.Audio == nil || p.Audio.Format != "mp3" || p.Number != i+1 {
			t.Fatal(i, p)
		}
	}
	checkSent(t, f)
	if files := spoolFiles(t, f.spool); len(files) != 0 {
		t.Fatal("spool files kept after the transcode:", files)
	}
	// The same pieces again come back from the reuse by tag, with nothing fetched or sent.
	opens := f.files.opens
	again := f.settled(t, f.start(t, ids[1]).ID)
	if again.Pieces[0].State != PieceReady || f.files.opens != opens || len(f.putter.puts) != 3 {
		t.Fatal(again, f.files.opens, f.putter.puts)
	}
}

// checkSent fails unless each of the three originals went to Yoto as MP3 with its length, and
// where it came from was kept.
func checkSent(t *testing.T, f *copyFixture) {
	t.Helper()
	if len(f.putter.puts) != 3 || len(f.store.copied) != 3 {
		t.Fatal(f.putter.puts, f.store.copied)
	}
	sent := map[string]bool{}
	for _, put := range f.putter.puts {
		_, typeAndSize, _ := strings.Cut(put, " ")
		sent[typeAndSize] = true
	}
	if !sent["audio/mpeg 100"] || !sent["audio/mpeg 200"] || !sent["audio/mpeg 300"] {
		t.Fatal("each file goes with its type and length:", f.putter.puts)
	}
	i := slices.IndexFunc(f.store.copied, func(c Copied) bool { return c.Start == 1811.6 })
	if i < 0 || f.store.copied[i].End != 5411.6 || f.store.copied[i].Audio.SHA256 == "" {
		t.Fatal(f.store.copied)
	}
}

func TestCopyRefusesOriginalsThatAreNotWhatWasListed(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*copyFixture)
		want   string
	}{
		"short body":      {func(f *copyFixture) { f.files.data["f1"], f.files.length["f1"] = f.files.data["f1"][:40], 100 }, FailShort},
		"other length":    {func(f *copyFixture) { f.files.length["f1"] = 150 }, FailChanged},
		"changed":         {func(f *copyFixture) { f.files.etag["f1"] = `"other"` }, FailChanged},
		"no room":         {func(f *copyFixture) { f.free = 10 }, FailNoSpace},
		"spool too small": {func(f *copyFixture) { f.opts.SpoolLimit = 50 }, FailSpoolFull},
		"service failure": {func(f *copyFixture) { f.files.openErr = services.Failure{Code: services.FailUnreachable} }, "service_unreachable"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCopyFixture(t)
			ids := f.ids(t)
			tc.change(f)
			go f.Run(t.Context())
			job := f.settled(t, f.start(t, ids[0]).ID)
			if p := job.Pieces[0]; p.State != PieceFailed || p.Error != tc.want {
				t.Fatal(p)
			}
			if len(f.putter.puts) != 0 {
				t.Fatal("a refused piece was sent", f.putter.puts)
			}
		})
	}
}

func TestAPieceThatNeedsCuttingNeedsFFmpeg(t *testing.T) {
	f := newCopyFixture(t)
	f.files.files[0].ContentType = "audio/mp4"
	if _, err := f.Plan(t.Context(), 1, "item-17", audiocut.LayoutParts, 0); !errors.Is(err, ErrNeedsFFmpeg) {
		t.Fatal(err)
	}
	f.files.listErr = services.Failure{Code: services.FailFiles}
	if _, err := f.Plan(t.Context(), 1, "item-17", audiocut.LayoutParts, 0); !errors.Is(err, services.Failure{Code: services.FailFiles}) {
		t.Fatal(err)
	}
}

func TestTryAgainMakesThePieceWithoutFetchingAgain(t *testing.T) {
	f := newCopyFixture(t)
	f.putter.fails = 1
	go f.Run(t.Context())
	job := f.settled(t, f.start(t, f.ids(t)[1]).ID)
	if p := job.Pieces[0]; p.State != PieceFailed || p.Error != FailUpload || len(spoolFiles(t, f.spool)) != 1 {
		t.Fatal(p, spoolFiles(t, f.spool))
	}
	if _, err := f.RetryCopy(job.ID, nil); err != nil {
		t.Fatal(err)
	}
	job = f.settled(t, job.ID)
	if p := job.Pieces[0]; p.State != PieceReady || f.files.opens != 1 || len(spoolFiles(t, f.spool)) != 0 {
		t.Fatal(p, f.files.opens, spoolFiles(t, f.spool))
	}
	if _, err := f.RetryCopy("0123456789abcdef01234567", nil); !errors.Is(err, ErrCopyUnknown) {
		t.Fatal(err)
	}
}

func TestAtMostTwoPiecesAreMadeAtOnceAndCancelStopsThem(t *testing.T) {
	f := newCopyFixture(t)
	ids := f.ids(t)
	f.files.hold = make(chan struct{})
	stop := f.running(t)
	job := f.start(t, ids...)
	f.twoOpen(t)
	time.Sleep(20 * time.Millisecond)
	if _, err := f.CancelCopy(job.ID); err != nil {
		t.Fatal(err)
	}
	job = f.settled(t, job.ID)
	stop()
	if f.files.most != 2 {
		t.Fatal("originals read at once:", f.files.most)
	}
	for _, p := range job.Pieces {
		if p.State != PieceFailed || p.Error != FailCancelled {
			t.Fatal(p)
		}
	}
}

// running runs the service until the answer is called, which waits until it has stopped.
func (f *copyFixture) running(t *testing.T) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	return func() { cancel(); <-done }
}

// twoOpen waits until two originals are being read.
func (f *copyFixture) twoOpen(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		f.files.mu.Lock()
		open := f.files.open
		f.files.mu.Unlock()
		if open == 2 {
			return
		}
	}
	t.Fatal("two originals were never read at once")
}

// An original that arrives just after its copy was cancelled used to land in a folder that
// had been removed already, and could stay there until a restart.
func TestACancelledCopyClearsItsFolderOnceItsPiecesStopped(t *testing.T) {
	f := newCopyFixture(t)
	ids := f.ids(t)
	f.files.hold, f.files.late = make(chan struct{}), true
	stop := f.running(t)
	job := f.start(t, ids...)
	f.twoOpen(t)
	if _, err := f.CancelCopy(job.ID); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(f.spool, job.ID)
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(folder); err != nil {
		t.Fatal("the folder went while pieces still used it:", err)
	}
	close(f.files.hold)
	stop()
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("a cancelled copy left its folder:", spoolFiles(t, f.spool), err)
	}
	if f.spoolUsed != 0 {
		t.Fatal("room still taken:", f.spoolUsed)
	}
}

func TestStartupClearsWhatACrashLeftInTheSpool(t *testing.T) {
	f := newCopyFixture(t)
	left := filepath.Join(f.spool, "0123456789abcdef01234567")
	other := filepath.Join(f.spool, "notes")
	for _, dir := range []string{left, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pc-1"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for _, err := os.Stat(left); err == nil && time.Now().Before(deadline); _, err = os.Stat(left) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Fatal("a crashed job's folder is still there", err)
	}
	if _, err := os.Stat(filepath.Join(other, "pc-1")); err != nil {
		t.Fatal("a folder that is not a job's was removed", err)
	}
}

func TestCopyRequestsAreChecked(t *testing.T) {
	f := newCopyFixture(t)
	for _, req := range []CopyRequest{
		{Service: 0, Item: "item-17", Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Service: 1, Item: "../x", Layout: audiocut.LayoutParts, Pieces: []string{"pc-1"}},
		{Service: 1, Item: "item-17", Layout: "single", Pieces: []string{"pc-1"}},
		{Service: 1, Item: "item-17", Layout: audiocut.LayoutChunks, Pieces: []string{"pc-1"}},
		{Service: 1, Item: "item-17", Layout: audiocut.LayoutParts, Target: 600, Pieces: []string{"pc-1"}},
		{Service: 1, Item: "item-17", Layout: audiocut.LayoutParts},
		{Service: 1, Item: "item-17", Layout: audiocut.LayoutParts, Pieces: []string{"pc-1", "pc-1"}},
		{Service: 1, Item: "item-17", Layout: audiocut.LayoutParts, Pieces: []string{"a/b"}},
	} {
		if _, err := f.StartCopy(req); !errors.Is(err, ErrInvalid) {
			t.Fatal(req, err)
		}
	}
	plain, _ := newTestService(t, &fakeYoto{})
	if _, err := plain.StartCopy(CopyRequest{}); !errors.Is(err, ErrNoCopy) {
		t.Fatal(err)
	}
	if _, err := plain.Plan(t.Context(), 1, "item-17", audiocut.LayoutParts, 0); !errors.Is(err, ErrNoCopy) {
		t.Fatal(err)
	}
}
