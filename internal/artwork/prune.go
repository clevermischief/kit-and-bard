package artwork

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// Prune removes only hash-named regular cache files that have no current
// reference and have been unused for a day, then the tiles of originals that are gone.
// Kept files (Keep) are never removed.
// It never traverses other folders.
func (c *Cache) Prune(ctx context.Context) error {
	files, err := os.ReadDir(c.opts.Root)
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
		if err := c.pruneFile(ctx, file.Name(), info.ModTime()); err != nil {
			return err
		}
	}
	return c.pruneTiles(ctx)
}

func (c *Cache) pruneFile(ctx context.Context, key string, modified time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	item := c.entries[key]
	if item != nil && item.seen.After(modified) {
		modified = item.seen
	}
	if c.kept[key] || (item != nil && c.keptURL(item.url)) || (item != nil && item.running != nil) || c.opts.Now().Sub(modified) < 24*time.Hour {
		c.mu.Unlock()
		return nil
	}
	if item == nil {
		item = &entry{}
		c.entries[key] = item
	}
	item.running = make(chan struct{})
	c.mu.Unlock()
	err := os.Remove(filepath.Join(c.opts.Root, key))
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil || os.IsNotExist(err) {
		c.bytes -= c.files[key]
		delete(c.files, key)
		if c.opts.Now().Sub(item.seen) >= 24*time.Hour {
			delete(c.entries, key)
		}
		err = nil
	}
	close(item.running)
	item.running = nil
	return err
}
