package studio

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

// rebuildTracks gives an edited chapter the draft's tracks, in the draft's order. A track with a key is the chapter's own: a copy of it as Yoto has it, with only
// its title, icon and stream address changed. A track without one is new, with a key after
// the largest the chapter had. Tracks the draft no longer lists are dropped. The chapter's
// length and size follow its tracks.
func rebuildTracks(c map[string]any, it builder.Item) error {
	if len(it.Tracks) == 0 {
		return nil
	}
	original, next := ownTracks(c)
	label, _ := c["overlayLabel"].(string)
	chapterDisplay := displayOf(c)
	tracks, placed := make([]any, 0, len(it.Tracks)), map[string]bool{}
	for i, t := range it.Tracks {
		if t.Key == "" {
			next++
			m, err := newTrack(next, label, chapterDisplay, t)
			if err != nil {
				return err
			}
			tracks = append(tracks, m)
			continue
		}
		m, ok := original[t.Key]
		if !ok || placed[t.Key] {
			return fmt.Errorf("%w: track %d of a chapter is not on the card", ErrInvalid, i+1)
		}
		placed[t.Key] = true
		tracks = append(tracks, editTrack(m, t, chapterDisplay))
	}
	c["tracks"] = tracks
	if _, had := c["duration"]; had || hasAudio(tracks) {
		total := chapterTotals([]any{c})
		c["duration"], c["fileSize"] = total.seconds, total.bytes
	}
	return nil
}

// replaceSource gives an edited chapter's one track the draft's source when the parent
// changed it: a new stream address, or a new file. Without this, saving kept the old
// address and changed only the title and icon. A stream track and its chapter lose any
// length and size; a file's chapter takes its track's.
func replaceSource(c map[string]any, it builder.Item) {
	tracks := list(c, "tracks")
	if len(it.Tracks) > 0 || len(tracks) != 1 || (it.Audio == nil && it.Stream == nil) {
		return
	}
	only, _ := tracks[0].(map[string]any)
	if only == nil {
		return
	}
	fresh := builder.SourceTrack(1, "", nil, builder.Track{Audio: it.Audio, Stream: it.Stream})
	if url, _ := only["trackUrl"].(string); url == fresh.TrackURL && only["type"] == fresh.Type {
		return
	}
	only["type"], only["trackUrl"] = fresh.Type, fresh.TrackURL
	setOrDrop(only, "format", fresh.Format)
	setOrDrop(only, "channels", fresh.Channels)
	if fresh.Type == "stream" {
		for _, m := range []map[string]any{only, c} {
			delete(m, "duration")
			delete(m, "fileSize")
		}
		return
	}
	only["duration"], only["fileSize"] = fresh.Duration, fresh.FileSize
	total := chapterTotals([]any{c})
	c["duration"], c["fileSize"] = total.seconds, total.bytes
}

func setOrDrop(m map[string]any, field, value string) {
	if value == "" {
		delete(m, field)
		return
	}
	m[field] = value
}

// ownTracks are the chapter's tracks by key, and the largest numbered key among them.
func ownTracks(c map[string]any) (map[string]map[string]any, int) {
	original, largest := map[string]map[string]any{}, 0
	for _, tr := range list(c, "tracks") {
		m, _ := tr.(map[string]any)
		key, _ := m["key"].(string)
		original[key] = m
		if n, err := strconv.Atoi(strings.TrimSpace(key)); err == nil && n > largest {
			largest = n
		}
	}
	return original, largest
}

func newTrack(n int, label string, chapter *yoto.Display, t builder.Track) (map[string]any, error) {
	display := chapter
	if t.Icon != "" || t.WebIcon != "" {
		display = &yoto.Display{Icon16x16: t.Icon, IconURL16x16: t.WebIcon}
	}
	track := builder.SourceTrack(n, label, display, t)
	raw, err := json.Marshal(track)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

// editTrack changes a copy of one of the chapter's own tracks: its title, its stream's
// address, and its icon when the one it shows (its own, else the chapter's) differs from
// the draft's.
func editTrack(original map[string]any, t builder.Track, chapter *yoto.Display) map[string]any {
	m := make(map[string]any, len(original))
	for k, v := range original {
		m[k] = v
	}
	if title := strings.TrimSpace(t.Title); title != "" {
		m["title"] = title
	}
	if kind, _ := m["type"].(string); kind == "stream" && t.Stream != nil && t.Stream.URL != "" {
		m["trackUrl"] = t.Stream.URL
	}
	for _, f := range []struct{ field, want, chapter string }{
		{"icon16x16", t.Icon, displayIcon(chapter)}, {"iconUrl16x16", t.WebIcon, displayWeb(chapter)},
	} {
		own := iconOf(m, f.field)
		shown, wanted := own, f.want
		if shown == "" {
			shown = f.chapter
		}
		if wanted == "" {
			wanted = f.chapter
		}
		if shown != wanted {
			if f.want == f.chapter {
				setIcon(m, f.field, "") // shows the chapter's again
			} else {
				setIcon(m, f.field, f.want)
			}
		}
	}
	return m
}

func displayOf(c map[string]any) *yoto.Display {
	icon, web := iconOf(c, "icon16x16"), iconOf(c, "iconUrl16x16")
	if icon == "" && web == "" {
		return nil
	}
	return &yoto.Display{Icon16x16: icon, IconURL16x16: web}
}

func hasAudio(tracks []any) bool {
	for _, tr := range tracks {
		m, _ := tr.(map[string]any)
		if kind, _ := m["type"].(string); kind != "stream" {
			return true
		}
	}
	return false
}

func displayIcon(d *yoto.Display) string {
	if d == nil {
		return ""
	}
	return d.Icon16x16
}

func displayWeb(d *yoto.Display) string {
	if d == nil {
		return ""
	}
	return d.IconURL16x16
}
