// Package reviewvideo runs the review's existing canvas renderer in an optional local Chrome.
package reviewvideo

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"kitandbard/internal/artwork"
)

const Timeout = 3 * time.Minute

var (
	ErrBusy        = errors.New("review encoder busy")
	ErrUnavailable = errors.New("review encoder unavailable")
)

type Card struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Milliseconds int64  `json:"ms"`
	Days         int    `json:"days"`
	Art          string `json:"art"`
}

type Job struct {
	Shape  string `json:"shape"`
	Width  int    `json:"width"`
	Period string `json:"period"`
	Locale string `json:"locale"`
	Total  int    `json:"total"`
	Days   int    `json:"days"`
	Cards  []Card `json:"cards"`
}

func validShape(shape string) bool { return shape == "story" || shape == "post" || shape == "square" }
func validWidth(width int) bool    { return width == 720 || width == 1080 || width == 2160 }

func (j Job) Valid() bool {
	if !validShape(j.Shape) || !validWidth(j.Width) || len(j.Cards) < 10 || len(j.Cards) > 150 ||
		j.Total < len(j.Cards) || j.Days < 1 || j.Days > 366 || len(j.Period) > 512 || len(j.Locale) > 96 {
		return false
	}
	for _, card := range j.Cards {
		if !card.valid(j.Days) {
			return false
		}
	}
	return true
}

func (c Card) valid(days int) bool {
	return c.ID != "" && len(c.ID) <= 512 && len(c.Title) <= 4096 && c.Milliseconds >= 30_000 && c.Days >= 0 && c.Days <= days &&
		(c.Art == "" || artwork.ValidKey(strings.TrimSuffix(c.Art, "/"+artwork.TileVariant)))
}

type Artwork interface {
	CachedCover(context.Context, string, bool) ([]byte, string, error)
}

type Worker struct {
	root  context.Context
	path  string
	web   fs.FS
	art   Artwork
	slot  chan struct{}
	probe chan struct{}
	sizes map[string][]int
}

// New enables the worker only for an explicitly installed executable and a built renderer.
func New(ctx context.Context, path string, web fs.FS, art Artwork) (*Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) {
		return nil, ErrUnavailable
	}
	executable, err := exec.LookPath(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	if _, err := fs.Stat(web, "review-renderer.html"); err != nil {
		return nil, ErrUnavailable
	}
	return &Worker{root: ctx, path: executable, web: web, art: art, slot: make(chan struct{}, 1), probe: make(chan struct{}, 1)}, nil
}

func (w *Worker) Widths(ctx context.Context, shape string) ([]int, error) {
	if !validShape(shape) {
		return nil, ErrUnavailable
	}
	select {
	case w.probe <- struct{}{}:
		defer func() { <-w.probe }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if w.sizes != nil {
		return w.sizes[shape], nil
	}
	data, err := w.execute(ctx, Job{})
	if err != nil {
		return nil, err
	}
	var result map[string][]int
	if json.Unmarshal(data, &result) != nil {
		return nil, ErrUnavailable
	}
	for _, name := range []string{"story", "post", "square"} {
		if result[name] == nil {
			return nil, ErrUnavailable
		}
		for _, width := range result[name] {
			if !validWidth(width) {
				return nil, ErrUnavailable
			}
		}
	}
	w.sizes = result
	return result[shape], nil
}

func (w *Worker) Render(ctx context.Context, job Job) ([]byte, error) {
	if !job.Valid() {
		return nil, ErrUnavailable
	}
	return w.execute(ctx, job)
}

func (w *Worker) execute(ctx context.Context, job Job) ([]byte, error) {
	select {
	case w.slot <- struct{}{}:
		defer func() { <-w.slot }()
	default:
		return nil, ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	stopOnShutdown := context.AfterFunc(w.root, cancel)
	defer stopOnShutdown()
	defer cancel()
	profile, err := os.MkdirTemp("", "kitandbard-review-*")
	if err != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = os.RemoveAll(profile) }()
	host, err := w.serveJob(ctx, job)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer host.close()
	processCtx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(processCtx, w.path, "--headless=new", "--incognito", "--disable-background-networking", //nolint:gosec // operator-configured REVIEW_CHROME_PATH with fixed headless flags
		"--disable-sync", "--disable-extensions", "--disable-default-apps", "--no-first-run",
		"--no-default-browser-check", "--disable-dev-shm-usage", "--user-data-dir="+profile, host.page)
	cmd.Env = browserEnvironment()
	if err := cmd.Start(); err != nil {
		return nil, ErrUnavailable
	}
	exited := make(chan struct{})
	go func() { defer close(exited); _ = cmd.Wait() }()
	defer func() { stop(); <-exited }()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-exited:
		return nil, ErrUnavailable
	case data := <-host.result:
		if len(data) == 0 {
			return nil, ErrUnavailable
		}
		return data, nil
	}
}
