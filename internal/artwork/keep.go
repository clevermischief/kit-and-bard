package artwork

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// keepDir holds one empty file per kept key: artwork Prune never removes. Card icons are
// kept for good: they are tiny, the picker shows hundreds at
// once, and fetching them again from Yoto made it take half a minute.
const keepDir = "keep"

func (c *Cache) keepRoot() string { return filepath.Join(c.opts.Root, keepDir) }

// loadKept reads which keys are kept, once, when the cache opens.
func (c *Cache) loadKept() error {
	if err := os.MkdirAll(c.keepRoot(), 0o700); err != nil {
		return err
	}
	files, err := os.ReadDir(c.keepRoot())
	if err != nil {
		return err
	}
	for _, f := range files {
		if ValidKey(f.Name()) && f.Type().IsRegular() {
			c.kept[f.Name()] = true
		}
	}
	return nil
}

// Keep registers a trusted reference as URL does and marks it so Prune never removes its
// file, now or after a restart. The mark is written once; later calls cost no I/O.
func (c *Cache) Keep(ctx context.Context, raw, version string) (string, error) {
	local := c.URL(raw, version)
	if local == "" {
		return "", errors.New("artwork reference not accepted")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := c.markKept(filepath.Base(local)); err != nil {
		return "", err
	}
	return local, nil
}

// markKept writes a key's mark once; later calls cost no I/O.
func (c *Cache) markKept(key string) error {
	c.mu.Lock()
	known := c.kept[key]
	c.mu.Unlock()
	if known {
		return nil
	}
	if err := os.WriteFile(filepath.Join(c.keepRoot(), key), nil, 0o600); err != nil {
		return err
	}
	c.mu.Lock()
	c.kept[key] = true
	c.mu.Unlock()
	return nil
}

// keptURL reports whether Options.KeepURL keeps whatever this address names.
func (c *Cache) keptURL(raw string) bool {
	return raw != "" && c.opts.KeepURL != nil && c.opts.KeepURL(raw)
}
