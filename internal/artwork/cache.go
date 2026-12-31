// Package artwork stores the original raster bytes of household artwork, and the smaller
// copies of covers the dashboard shows (tiles).
package artwork

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kitandbard/internal/yoto"
)

type Options struct {
	Root  string
	Fetch func(context.Context, string) ([]byte, error)
	Now   func() time.Time
	Limit int64
	// KeepURL, if set, marks the addresses whose files are kept for good once downloaded
	// (Keep): card icons.
	KeepURL func(string) bool
}
type entry struct {
	url     string
	seen    time.Time
	running chan struct{}
	failed  time.Time
}
type Status struct {
	Registered int   `json:"registered"`
	Ready      int   `json:"ready"`
	Failed     int   `json:"failed"`
	Bytes      int64 `json:"bytes"`
}
type Cache struct {
	opts    Options
	mu      sync.Mutex
	entries map[string]*entry
	files   map[string]int64
	bytes   int64
	slots   chan struct{}
	// Tiles: sizes of the stored copies, originals served as they are, copies being
	// made, and the slots that bound how many are made at once.
	tiles    map[string]int64
	plain    map[string]bool
	building map[string]chan struct{}
	encoders chan struct{}
	kept     map[string]bool // keys Prune never removes (Keep)
}

func New(ctx context.Context, opts Options) (*Cache, error) {
	if opts.Root == "" || opts.Fetch == nil || opts.Now == nil || opts.Limit < 4<<20 {
		return nil, errors.New("artwork dependencies are required")
	}
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, errors.New("invalid artwork directory")
	}
	opts.Root = root
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	c := &Cache{opts: opts, entries: make(map[string]*entry), files: make(map[string]int64), slots: make(chan struct{}, 2),
		tiles: make(map[string]int64), plain: make(map[string]bool), building: make(map[string]chan struct{}), encoders: make(chan struct{}, 2), kept: make(map[string]bool)}
	if err := c.loadKept(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.tileRoot(), 0o700); err != nil {
		return nil, err
	}
	if err := c.scan(ctx, root, c.files); err != nil {
		return nil, err
	}
	if err := c.scan(ctx, c.tileRoot(), c.tiles); err != nil {
		return nil, err
	}
	return c, nil
}

func ValidKey(key string) bool {
	return len(key) == 64 && strings.Trim(key, "0123456789abcdef") == ""
}

// URL registers a trusted metadata reference without I/O. Both source and card
// version form the key, so a changed cover gets a new immutable browser URL.
func (c *Cache) URL(raw, version string) string {
	if yoto.SafeCacheArtworkURL(raw) == "" {
		return ""
	}
	if date, err := time.Parse(time.RFC3339Nano, version); err == nil {
		version = strconv.FormatInt(date.UnixMilli(), 10)
	}
	sum := sha256.Sum256([]byte(raw + "\x00" + version))
	key := hex.EncodeToString(sum[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing := c.entries[key]; existing != nil {
		existing.seen = c.opts.Now()
		if existing.url == "" {
			existing.url = raw
		}
	} else {
		if len(c.entries) >= 50000 {
			return ""
		}
		c.entries[key] = &entry{url: raw, seen: c.opts.Now()}
	}
	return "/api/v1/artwork/" + key
}

func (c *Cache) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	status := Status{Registered: len(c.entries), Bytes: c.bytes}
	for key, entry := range c.entries {
		if _, exists := c.files[key]; exists {
			status.Ready++
		} else if !entry.failed.IsZero() {
			status.Failed++
		}
	}
	return status
}

// Clear removes cached artwork originals and tiles from disk without following symlinks,
// keeping registered metadata URLs so covers can refill lazily when viewed.
func (c *Cache) Clear(ctx context.Context) (int, int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	removed, freed, err := clearArtworkDir(ctx, c.opts.Root)
	if err != nil {
		return removed, freed, err
	}
	tileRemoved, tileFreed, err := clearArtworkDir(ctx, c.tileRoot())
	removed += tileRemoved
	freed += tileFreed
	if err != nil {
		return removed, freed, err
	}
	c.files = make(map[string]int64)
	c.tiles = make(map[string]int64)
	c.plain = make(map[string]bool)
	c.kept = make(map[string]bool)
	c.bytes = 0
	return removed, freed, nil
}

func clearArtworkDir(ctx context.Context, dir string) (int, int64, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	removed := 0
	var freed int64
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return removed, freed, err
		}
		target := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(target)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, freed, err
		}
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			continue
		}
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, freed, err
		}
		removed++
		freed += info.Size()
	}
	return removed, freed, nil
}

// scan counts the hash-named files of one folder into sizes and the byte total.
func (c *Cache) scan(ctx context.Context, dir string, sizes map[string]int64) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ValidKey(file.Name()) || !file.Type().IsRegular() {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return err
		}
		sizes[file.Name()] = info.Size()
		c.bytes += info.Size()
	}
	return nil
}
