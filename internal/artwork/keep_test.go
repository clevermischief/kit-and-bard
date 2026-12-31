package artwork

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A kept icon outlives Prune long after it was last used, also after a restart, when the
// cache no longer remembers who registered it.
func TestKeptFilesSurvivePruneAndRestart(t *testing.T) {
	root := t.TempDir()
	data := animatedFixture(t)
	at := time.Unix(2000000000, 0)
	open := func() *Cache {
		c, err := New(t.Context(), Options{Root: root, Limit: 4 << 20, Now: func() time.Time { return at },
			Fetch: func(context.Context, string) ([]byte, error) { return data, nil }})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := open()
	icon, err := c.Keep(t.Context(), "https://cdn.yoto.io/icon", "")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := c.Keep(t.Context(), "https://cdn.yoto.io/icon", ""); err != nil || again != icon {
		t.Fatalf("second Keep: %q, %v", again, err)
	}
	cover := c.URL("https://cdn.yoto.io/cover", "")
	for _, local := range []string{icon, cover} {
		if err := c.Warm(t.Context(), local); err != nil {
			t.Fatal(err)
		}
	}
	at = at.Add(30 * 24 * time.Hour)
	restarted := open()
	if err := restarted.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(icon, "/api/v1/artwork/"))); err != nil {
		t.Fatal("kept icon pruned")
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(cover, "/api/v1/artwork/"))); !os.IsNotExist(err) {
		t.Fatal("unused cover retained")
	}
}

// With KeepURL, an icon is kept the moment it is downloaded, with no Keep call.
func TestKeepURLKeepsDownloadedIcons(t *testing.T) {
	root := t.TempDir()
	data := animatedFixture(t)
	at := time.Unix(2000000000, 0)
	c, err := New(t.Context(), Options{Root: root, Limit: 4 << 20, Now: func() time.Time { return at },
		KeepURL: func(raw string) bool { return strings.Contains(raw, "/icons/") },
		Fetch:   func(context.Context, string) ([]byte, error) { return data, nil }})
	if err != nil {
		t.Fatal(err)
	}
	icon, cover := c.URL("https://cdn.yoto.io/icons/abc", ""), c.URL("https://cdn.yoto.io/cover", "")
	for _, local := range []string{icon, cover} {
		if _, _, err := c.Read(t.Context(), strings.TrimPrefix(local, "/api/v1/artwork/")); err != nil {
			t.Fatal(err)
		}
	}
	at = at.Add(30 * 24 * time.Hour)
	if err := c.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(icon, "/api/v1/artwork/"))); err != nil {
		t.Fatal("downloaded icon pruned")
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(cover, "/api/v1/artwork/"))); !os.IsNotExist(err) {
		t.Fatal("cover kept")
	}
}
