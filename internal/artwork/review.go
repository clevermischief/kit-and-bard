package artwork

import (
	"context"
	"os"
)

// CachedCover reads the copy already used by the review preview. Rendering a video
// never schedules an upstream download. An original also serves when no smaller tile was kept.
func (c *Cache) CachedCover(ctx context.Context, key string, tile bool) ([]byte, string, error) {
	if !ValidKey(key) {
		return nil, "", os.ErrNotExist
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if tile {
		data, err := c.readTile(ctx, key)
		if err == nil {
			return data, tileMediaType, nil
		}
		if !os.IsNotExist(err) {
			return nil, "", err
		}
	}
	return c.readFile(ctx, key)
}
