package artwork

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"kitandbard/internal/yoto"
)

// Tiles are the dashboard's copies of covers: lossy WebP at most TileWidth across,
// made once from the cached original and kept beside it. The original is never changed.
const (
	// TileVariant names the recipe in the address and the folder. Change it with the
	// recipe, so a browser holding an immutable copy fetches the new one.
	TileVariant   = "tile1"
	TileWidth     = yoto.CoverWidth
	tileQuality   = 80
	tileMediaType = "image/webp"
)

type tileState int

const (
	tileClaimed  tileState = iota // nobody is making it: the caller makes it now
	tileBuilding                  // another request is making it
	tileStored                    // the copy is on disk
	tileOriginal                  // the original is served as it is
)

func (c *Cache) tileRoot() string { return filepath.Join(c.opts.Root, TileVariant) }

// CoverURL registers a cover as URL does and returns the address of its tile. The cover is
// fetched at the dashboard width; a default MYO cover is keyed by its address alone, so
// every card that uses it shares one file.
func (c *Cache) CoverURL(raw, version string) string {
	source, stock := yoto.CoverSource(raw)
	if stock {
		version = ""
	}
	local := c.URL(source, version)
	if local == "" {
		return ""
	}
	return local + "/" + TileVariant
}

// Tile answers a cover's tile, making it from the original the first time. An original
// the copy cannot improve (animated, or not made smaller) is answered as it is.
func (c *Cache) Tile(ctx context.Context, key string) ([]byte, string, error) {
	if !ValidKey(key) {
		return nil, "", os.ErrNotExist
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		state, wait := c.claimTile(key)
		switch state {
		case tileClaimed:
			return c.buildTile(ctx, key)
		case tileBuilding:
			if err := waitArtwork(ctx, wait); err != nil {
				return nil, "", err
			}
		case tileOriginal:
			return c.Read(ctx, key)
		case tileStored:
			if data, err := c.readTile(ctx, key); err == nil {
				return data, tileMediaType, nil
			}
			c.forgetTile(key)
		}
	}
}

func (c *Cache) warmTile(ctx context.Context, key string) error {
	c.mu.Lock()
	_, stored := c.tiles[key]
	done := stored || c.plain[key]
	c.mu.Unlock()
	if done {
		return ctx.Err()
	}
	_, _, err := c.Tile(ctx, key)
	return err
}

func (c *Cache) claimTile(key string) (tileState, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.building[key]; wait != nil {
		return tileBuilding, wait
	}
	if _, stored := c.tiles[key]; stored {
		return tileStored, nil
	}
	if c.plain[key] {
		return tileOriginal, nil
	}
	c.building[key] = make(chan struct{})
	return tileClaimed, nil
}

func (c *Cache) buildTile(ctx context.Context, key string) ([]byte, string, error) {
	defer c.releaseTile(key)
	original, mediaType, err := c.Read(ctx, key)
	if err != nil {
		return nil, "", err
	}
	select {
	case c.encoders <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	tile, failed := makeTile(original, mediaType, TileWidth)
	<-c.encoders
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if failed != nil || tile == nil {
		c.mu.Lock()
		c.plain[key] = true
		c.mu.Unlock()
		return original, mediaType, nil
	}
	// A copy that cannot be kept (a full cache) is still the better answer for this request.
	_ = c.commit(ctx, filepath.Join(c.tileRoot(), key), tile, func() { c.tiles[key] = int64(len(tile)) })
	return tile, tileMediaType, nil
}

func (c *Cache) releaseTile(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.building[key]; wait != nil {
		close(wait)
		delete(c.building, key)
	}
}

func (c *Cache) readTile(ctx context.Context, key string) ([]byte, error) {
	file, err := os.Open(filepath.Join(c.tileRoot(), key))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if mediaType, err := Validate(data); err != nil || mediaType != tileMediaType {
		return nil, os.ErrInvalid
	}
	return data, nil
}

func (c *Cache) forgetTile(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bytes -= c.tiles[key]
	delete(c.tiles, key)
}

// pruneTiles removes copies whose original is gone, and forgets which originals were
// served as they are, so a returning cover is looked at afresh.
func (c *Cache) pruneTiles(ctx context.Context) error {
	c.mu.Lock()
	var orphans []string
	for key := range c.tiles {
		if _, kept := c.files[key]; !kept && c.building[key] == nil {
			orphans = append(orphans, key)
		}
	}
	for key := range c.plain {
		if _, kept := c.files[key]; !kept {
			delete(c.plain, key)
		}
	}
	c.mu.Unlock()
	for _, key := range orphans {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.forgetTile(key)
		if err := os.Remove(filepath.Join(c.tileRoot(), key)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
