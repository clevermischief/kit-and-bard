package artwork

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const retryDelay = 5 * time.Minute

// Read never starts an unowned goroutine. Concurrent misses share the first
// request's bounded work; waiting callers can cancel independently.
func (c *Cache) Read(ctx context.Context, key string) ([]byte, string, error) {
	if !ValidKey(key) {
		return nil, "", os.ErrNotExist
	}
	for {
		data, mediaType, retry, err := c.readAttempt(ctx, key)
		if !retry {
			return data, mediaType, err
		}
	}
}

func (c *Cache) readAttempt(ctx context.Context, key string) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	item, cached, waiting, err := c.prepareRead(key)
	if err != nil {
		return nil, "", false, err
	}
	if cached {
		data, mediaType, err := c.readFile(ctx, key)
		if err == nil {
			if c.keptURL(item.url) {
				_ = c.markKept(key) // a file from before icons were kept
			}
			return data, mediaType, false, nil
		}
		c.forgetFile(key)
		return nil, "", true, nil
	}
	if waiting != nil {
		err := waitArtwork(ctx, waiting)
		return nil, "", err == nil, err
	}
	data, mediaType, err := c.completeDownload(ctx, key, item)
	return data, mediaType, false, err
}

func waitArtwork(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

func (c *Cache) completeDownload(ctx context.Context, key string, item *entry) ([]byte, string, error) {
	data, mediaType, err := c.download(ctx, key, item.url)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil && ctx.Err() == nil {
		item.failed = c.opts.Now()
	} else {
		item.failed = time.Time{}
	}
	close(item.running)
	item.running = nil
	return data, mediaType, err
}

func (c *Cache) prepareRead(key string) (*entry, bool, <-chan struct{}, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item := c.entries[key]
	if item == nil || item.url == "" {
		return nil, false, nil, os.ErrNotExist
	}
	item.seen = c.opts.Now()
	if item.running != nil {
		return item, false, item.running, nil
	}
	if _, exists := c.files[key]; exists {
		return item, true, nil, nil
	}
	if !item.failed.IsZero() && c.opts.Now().Sub(item.failed) < retryDelay {
		return nil, false, nil, errors.New("artwork temporarily unavailable")
	}
	item.running = make(chan struct{})
	return item, false, nil, nil
}

func (c *Cache) forgetFile(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bytes -= c.files[key]
	delete(c.files, key)
}

func (c *Cache) download(ctx context.Context, key, source string) ([]byte, string, error) {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	defer func() { <-c.slots }()
	data, err := c.opts.Fetch(ctx, source)
	if err != nil {
		return nil, "", errors.New("artwork download unavailable")
	}
	mediaType, err := Validate(data)
	if err != nil {
		return nil, "", err
	}
	if err := c.writeFile(ctx, key, data); err != nil {
		return nil, "", err
	}
	if c.keptURL(source) {
		_ = c.markKept(key) // unmarked, the file is only pruned like any other
	}
	return data, mediaType, nil
}

func (c *Cache) readFile(ctx context.Context, key string) ([]byte, string, error) {
	file, err := os.Open(filepath.Join(c.opts.Root, key))
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	mediaType, err := Validate(data)
	return data, mediaType, err
}

func (c *Cache) writeFile(ctx context.Context, key string, data []byte) error {
	return c.commit(ctx, filepath.Join(c.opts.Root, key), data, func() { c.files[key] = int64(len(data)) })
}

// commit writes data atomically to path inside the byte limit; record runs under the lock
// once the file is in place.
func (c *Cache) commit(ctx context.Context, path string, data []byte, record func()) error {
	c.mu.Lock()
	if c.bytes+int64(len(data)) > c.opts.Limit {
		c.mu.Unlock()
		return errors.New("artwork cache is full")
	}
	c.bytes += int64(len(data)) // Reserve capacity before independent downloads commit.
	c.mu.Unlock()
	committed := false
	defer func() {
		if !committed {
			c.mu.Lock()
			c.bytes -= int64(len(data))
			c.mu.Unlock()
		}
	}()
	file, err := os.CreateTemp(filepath.Dir(path), ".artwork-*")
	if err != nil {
		return err
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	c.mu.Lock()
	record()
	c.mu.Unlock()
	committed = true
	return nil
}

// Warm fetches what a local address names ahead of the browser: the original, or for a
// cover's tile address (CoverURL) the original and its tile.
func (c *Cache) Warm(ctx context.Context, local string) error {
	key := strings.TrimPrefix(local, "/api/v1/artwork/")
	if original, tile := strings.CutSuffix(key, "/"+TileVariant); tile {
		return c.warmTile(ctx, original)
	}
	c.mu.Lock()
	_, exists := c.files[key]
	c.mu.Unlock()
	if exists {
		return ctx.Err()
	}
	_, _, err := c.Read(ctx, key)
	return err
}
