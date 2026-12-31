package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
	"kitandbard/internal/diskspace"
)

// Options wires the service.
type Options struct {
	SyncLibrary func(context.Context, []string) error // optional Players refresh after confirmed creation
	Store       Store
	Yoto        Yoto
	Streams     StreamChecker  // nil leaves stream checks unavailable
	Playable    Playable       // nil leaves Listen unavailable
	Writer      CardWriter     // nil leaves editing published cards unavailable
	Icons       IconReader     // nil leaves the icon catalogue empty
	Images      IconImages     // nil leaves icons unfolded and ungrouped
	Library     LibraryIcons   // nil leaves out the icons on the library's cards
	WebIcons    WebIconFetcher // nil leaves web icon checks unavailable
	Uploader    IconUploader   // nil leaves saving Pixel Lab icons unavailable
	Pictures    PictureFetcher // nil leaves fetching pictures for Pixel Lab unavailable
	Files       FileSource     // nil leaves copying connected titles unavailable
	Putter      AudioPutter    // nil leaves copying unavailable: it sends a piece to Yoto
	Kept        KeptSource     // nil leaves making kept files fit unavailable
	Web         WebFiles       // nil leaves fetching a file from a web address unavailable
	Keeper      FileKeeper     // nil leaves fetching unavailable: it keeps a fetched file
	SpoolDir    string         // where originals and pieces wait for Yoto (DATA_DIR/copy-spool); "" leaves copying unavailable
	// SpoolLimit bounds the originals held at once; DefaultSpoolLimit when zero.
	SpoolLimit int64
	// FFmpeg cuts, joins and converts pieces; nil copies only MP3 originals that fit.
	FFmpeg *audiocut.FFmpeg
	// FreeSpace answers the bytes free on the disk holding dir; ok false when it cannot
	// tell, and the piece is then only held to the per-piece limit. The platform's when nil.
	FreeSpace func(dir string) (free int64, ok bool)
	Now       func() time.Time
	Random    func(n int) int // a number in [0, n); random when nil
	Logger    *slog.Logger
	Poll      time.Duration // between transcode checks; 2 s when zero
	Wait      time.Duration // longest wait for one transcode; 15 min when zero
	Prepare   time.Duration // longest wait for a service to get a title's files; 2 h when zero
	FetchWait time.Duration // longest one fetch from a web address may take; an hour when zero
	Queue     time.Duration // longest wait for a GIF conversion slot; 5 s when zero
}

// Service is the builder's state: drafts in the store, uploads in memory.
type Service struct {
	opts    Options
	limits  builder.Limits
	jobs    chan uploadJob
	mu      sync.Mutex
	uploads map[string]*uploadEntry
	publish sync.Mutex // one card-making run at a time, so a retry never races itself

	indexJobs  chan struct{}
	indexing   bool                   // guarded by mu
	indexedAt  time.Time              // guarded by mu
	indexTried time.Time              // guarded by mu
	listened   map[string]listenEntry // guarded by mu
	iconFailed map[string]time.Time   // icon images that could not be fetched; guarded by mu
	savedIcons map[string]time.Time   // icons uploaded here, by media ID; guarded by mu
	converting chan struct{}          // a slot per GIF conversion running

	copies    map[string]*copyJob // copy jobs by id; guarded by mu
	copyJobs  chan *copyJob       // jobs Run starts
	copySlots chan struct{}       // a slot per piece being made and sent
	spoolUsed int64               // bytes of originals on disk or on their way; guarded by mu
	// keptRead is what was read of kept files, by content hash; guarded by mu.
	keptRead map[string]keptFact

	fetches   map[string]*fetchJob // fetches from a web address by id; guarded by mu
	fetchJobs chan *fetchJob       // fetches Run starts
	fetchSlot chan struct{}        // one fetch arrives at a time

	addJobs chan struct{} // a look for drafts that add themselves is asked for
	addRun  sync.Mutex    // one look at a time: a refused draft has lost its tick before the next
	added   []Added       // cards the server added by itself, oldest first; guarded by mu
}

// New checks the options and builds the service. Run follows the uploads.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Yoto == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("studio: store, Yoto, clock and logger are required")
	}
	if opts.Poll <= 0 {
		opts.Poll = 2 * time.Second
	}
	if opts.Queue <= 0 {
		opts.Queue = 5 * time.Second
	}
	if opts.Wait <= 0 {
		opts.Wait = 15 * time.Minute
	}
	if opts.Prepare <= 0 {
		opts.Prepare = defaultPrepare
	}
	if opts.FetchWait <= 0 {
		opts.FetchWait = defaultFetchWait
	}
	if opts.Random == nil {
		opts.Random = rand.IntN
	}
	if opts.FreeSpace == nil {
		opts.FreeSpace = diskspace.Available
	}
	if opts.SpoolLimit <= 0 {
		opts.SpoolLimit = DefaultSpoolLimit
	}
	return &Service{opts: opts, limits: builder.DefaultLimits(), jobs: make(chan uploadJob, maxUploads),
		uploads: map[string]*uploadEntry{}, indexJobs: make(chan struct{}, 1), converting: make(chan struct{}, convertSlots), listened: map[string]listenEntry{},
		iconFailed: map[string]time.Time{}, savedIcons: map[string]time.Time{},
		copies: map[string]*copyJob{}, copyJobs: make(chan *copyJob, maxCopyJobs), copySlots: make(chan struct{}, copyPieceSlots),
		keptRead: map[string]keptFact{}, addJobs: make(chan struct{}, 1),
		fetches: map[string]*fetchJob{}, fetchJobs: make(chan *fetchJob, maxFetches), fetchSlot: make(chan struct{}, 1)}, nil
}

// Limits are the card limits the service plans with.
func (s *Service) Limits() builder.Limits { return s.limits }

// Drafts lists saved drafts, newest first.
func (s *Service) Drafts(ctx context.Context) ([]Draft, error) {
	return s.opts.Store.Drafts(ctx, 200)
}

// Draft loads one draft.
func (s *Service) Draft(ctx context.Context, id int64) (Draft, error) {
	return s.opts.Store.Draft(ctx, id)
}

// CreateDraft saves a new draft.
func (s *Service) CreateDraft(ctx context.Context, d builder.Draft) (Draft, error) {
	body := Body{Draft: d}
	if err := checkBody(body); err != nil {
		return Draft{}, err
	}
	saved, err := s.opts.Store.CreateDraft(ctx, s.opts.Now(), body)
	if err == nil && d.AutoAdd {
		s.addSoon()
	}
	return saved, err
}

// UpdateDraft replaces a draft's content. The cards already made from it are kept: only
// the service records them. A save means the parent has the draft open, so why the server
// could not add it is forgotten.
func (s *Service) UpdateDraft(ctx context.Context, id, revision int64, d builder.Draft) (Draft, error) {
	current, err := s.opts.Store.Draft(ctx, id)
	if err != nil {
		return Draft{}, err
	}
	if current.Revision != revision {
		return Draft{}, ErrConflict
	}
	current.Body.Draft, current.Body.AddFailed = d, ""
	if err := checkBody(current.Body); err != nil {
		return Draft{}, err
	}
	saved, err := s.opts.Store.UpdateDraft(ctx, s.opts.Now(), current)
	if err == nil && d.AutoAdd {
		s.addSoon()
	}
	return saved, err
}

// DeleteDraft removes a draft. Cards made from it stay on Yoto.
func (s *Service) DeleteDraft(ctx context.Context, id, revision int64) error {
	return s.opts.Store.DeleteDraft(ctx, id, revision)
}

// Audio lists reusable audio, newest first.
func (s *Service) Audio(ctx context.Context) ([]Audio, error) {
	return s.opts.Store.Audio(ctx, 500)
}

// checkBody bounds what a draft may hold. Whether it makes a valid card is Validate's
// job when the cards are made; a draft may be unfinished.
func checkBody(b Body) error {
	if len(b.Items) > MaxItems || utf8.RuneCountInString(b.Title) > 4*builder.TitleMax {
		return ErrInvalid
	}
	for _, it := range b.Items {
		if !boundedItem(it) {
			return ErrInvalid
		}
	}
	raw, err := json.Marshal(b)
	if err != nil || len(raw) > maxDraftBytes {
		return ErrInvalid
	}
	return nil
}

// boundedItem reports whether one chapter and its tracks are within a draft's bounds.
func boundedItem(it builder.Item) bool {
	if utf8.RuneCountInString(it.Title) > 4*builder.TitleMax || len(it.Upload) > 128 || len(it.Tracks) > MaxItems || !boundedCopy(it.Copy) {
		return false
	}
	for _, t := range it.Tracks {
		if utf8.RuneCountInString(t.Title) > 4*builder.TitleMax || len(t.Upload) > 128 || !boundedCopy(t.Copy) {
			return false
		}
	}
	return true
}

// boundedCopy reports whether a copied piece's place holder is within the contract's ids.
func boundedCopy(c *builder.Copy) bool {
	if c == nil {
		return true
	}
	if len(c.Job) > 64 || !validPieceID(c.Piece) || len(c.Layout) > 10 || c.Seconds < 0 || c.Bytes < 0 || c.Media < 0 {
		return false
	}
	if c.Item == "" { // made from a kept file, which may since have been deleted
		return boundedKept(c)
	}
	return validPieceID(c.Item) && c.Media == 0 && c.Name == "" && c.From == 0 && c.To == 0 && c.Tempo == 0
}

// PartTitle names card n of a draft that makes several: "Title (1 of 3)". The base
// is shortened so the whole title stays within Yoto's limit.
func PartTitle(title string, p builder.Part) string {
	title = strings.TrimSpace(title)
	if p.Of <= 1 {
		return title
	}
	suffix := fmt.Sprintf(" (%d of %d)", p.Number, p.Of)
	if room := builder.TitleMax - utf8.RuneCountInString(suffix); utf8.RuneCountInString(title) > room {
		title = strings.TrimSpace(string([]rune(title)[:room]))
	}
	return title + suffix
}
