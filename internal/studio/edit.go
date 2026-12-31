package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/cardhistory"
	"kitandbard/internal/yoto"
)

var (
	ErrCardChanged = errors.New("card changed on Yoto since it was opened")
	ErrNotEditable = errors.New("card cannot be edited here")
)

// CardWriter posts a card body as it is, so an edited card keeps every field the builder
// does not set.
type CardWriter interface {
	SaveCardBody(ctx context.Context, body []byte) (string, error)
}

var plainNumber = regexp.MustCompile(`^[0-9]{1,4}$`)

// EditCard opens one of the household's own cards as a draft, or the draft already
// editing it, so a card is never edited in two drafts at once. The card is read fresh from
// Yoto, and its change time is kept so saving can refuse if it changes meanwhile.
func (s *Service) EditCard(ctx context.Context, cardID string) (Draft, error) {
	if s.opts.Writer == nil {
		return Draft{}, ErrNotEditable
	}
	s.publish.Lock()
	defer s.publish.Unlock()
	known, err := s.opts.Store.CardVersions(ctx)
	if err != nil {
		return Draft{}, err
	}
	if _, own := known[cardID]; !own {
		return Draft{}, ErrNotFound // only the household's own cards
	}
	if d, ok, err := s.opts.Store.DraftForCard(ctx, cardID); err != nil || (ok && d.Body.Edit != nil) {
		return d, err
	}
	card, err := s.editableNow(ctx, cardID)
	if err != nil {
		return Draft{}, err
	}
	draft, err := draftFromCard(card)
	if err != nil {
		return Draft{}, err
	}
	s.markMade(ctx, &draft) // audio Studio cut or made faster says so again
	digest, err := cardhistory.Fingerprint(card.Source, cardID)
	if err != nil {
		return Draft{}, err
	}
	if err = s.observe(ctx, card, "sync", 0); err != nil {
		return Draft{}, err
	}
	made, err := s.madeCover(ctx, card.CoverURL)
	if err != nil {
		return Draft{}, err
	}
	edit := &Edit{CardID: cardID, Digest: digest, Cover: made, CoverURL: card.CoverURL}
	if !card.UpdatedAt.IsZero() {
		edit.UpdatedAt = card.UpdatedAt.UnixMilli()
	}
	return s.opts.Store.CreateDraft(ctx, s.opts.Now(), Body{Draft: draft, Edit: edit})
}

// draftFromCard turns a card into one item per chapter, in order. A chapter with one usable
// track shows its audio or stream; any other chapter keeps its tracks as they are. A label
// that is just the chapter's number is left empty, so the chapter is renumbered if moved.
func draftFromCard(card yoto.OwnCardBody) (builder.Draft, error) {
	d := builder.Draft{Title: card.Title, Description: card.Description, Items: []builder.Item{}}
	seen := map[string]bool{}
	for start := 0; start < len(card.Tracks); {
		end := start
		for end < len(card.Tracks) && card.Tracks[end].Chapter == card.Tracks[start].Chapter {
			end++
		}
		group := card.Tracks[start:end]
		first := group[0]
		if first.ChapterKey == "" || seen[first.ChapterKey] {
			return builder.Draft{}, ErrNotEditable // chapters must be told apart to keep them
		}
		seen[first.ChapterKey] = true
		item := builder.Item{Title: chapterTitle(first), Icon: first.Icon, WebIcon: first.WebIcon, Chapter: first.ChapterKey}
		if first.Label != strconv.Itoa(len(d.Items)+1) {
			item.Label = first.Label
		}
		setChapterSource(&item, group)
		d.Items = append(d.Items, item)
		start = end
	}
	return d, nil
}

func chapterTitle(t yoto.OwnTrack) string {
	if t.ChapterTitle != "" {
		return trackTitle(t.ChapterTitle)
	}
	return trackTitle(t.Title)
}

func setChapterSource(item *builder.Item, group []yoto.OwnTrack) {
	if len(group) > 1 { // each track one row, editable one by one
		for _, t := range group {
			item.Tracks = append(item.Tracks, existingTrack(t, item.Icon))
		}
		return
	}
	only := group[0]
	item.Track = only.TrackKey
	if ref, ok := reusableTrack(only); ok {
		item.Audio = &ref
		return
	}
	if only.Type == "stream" && validStream(only.TrackURL) {
		item.Stream = &builder.Stream{URL: only.TrackURL, Format: only.Format}
		return
	}
	item.Kept = &builder.Kept{Tracks: 1}
	if only.Type != "stream" {
		item.Kept.Seconds, item.Kept.Bytes = only.Duration, only.FileSize
	}
}

// existingTrack is a track the chapter already has, found again by its key when the card
// is saved. A stream shows its address, which may be changed; an icon equal to the
// chapter's is left empty, so the track goes on showing the chapter's.
func existingTrack(t yoto.OwnTrack, chapterIcon string) builder.Track {
	track := builder.Track{Key: t.TrackKey, Title: trackTitle(t.Title), Kept: &builder.Kept{Tracks: 1}}
	if t.Icon != chapterIcon {
		track.Icon = t.Icon
	}
	if t.Type == "stream" && validStream(t.TrackURL) {
		track.Stream = &builder.Stream{URL: t.TrackURL, Format: t.Format}
	} else if t.Type != "stream" {
		track.Kept.Seconds, track.Kept.Bytes = t.Duration, t.FileSize
	}
	return track
}

// cardTotals is what an edited card holds, checked against the limits before it is saved.
type cardTotals struct {
	tracks  int
	seconds float64
	bytes   int64
}

func (t cardTotals) over(lim builder.Limits) bool {
	return t.tracks > lim.Tracks || t.seconds > lim.CardSeconds || (lim.CardBytes > 0 && t.bytes > lim.CardBytes)
}

// editedCard rebuilds a card from the body Yoto last returned, changing only what the draft
// edits: the title, description, chapter order, titles, labels and icons, removed chapters
// and new ones. Chapters keep their keys and every field the builder does not know; new
// chapters get keys not yet used.
func editedCard(source []byte, cardID string, d builder.Draft) ([]byte, cardTotals, error) {
	var top struct {
		Card json.RawMessage `json:"card"`
	}
	if err := json.Unmarshal(source, &top); err != nil || len(top.Card) == 0 {
		return nil, cardTotals{}, errors.New("invalid card body")
	}
	card, err := decodeObject(top.Card)
	if err != nil {
		return nil, cardTotals{}, err
	}
	content := object(card, "content")
	original, used := map[string]map[string]any{}, map[string]bool{}
	for _, c := range list(content, "chapters") {
		if m, ok := c.(map[string]any); ok {
			key, _ := m["key"].(string)
			original[key], used[key] = m, true
		}
	}
	chapters, err := editedChapters(d.Items, original, used)
	if err != nil {
		return nil, cardTotals{}, err
	}
	content["chapters"] = chapters
	card["content"], card["cardId"], card["title"] = content, cardID, strings.TrimSpace(d.Title)
	totals := chapterTotals(chapters)
	metadata := object(card, "metadata")
	if description := strings.TrimSpace(d.Description); description != "" {
		metadata["description"] = description
	} else {
		delete(metadata, "description")
	}
	// A chosen cover, ready-made or uploaded, replaces the whole cover; none
	// leaves it as it is.
	if url := yoto.CoverImageURL(d.Cover); url != "" {
		metadata["cover"] = map[string]any{"imageL": url}
	}
	media := object(metadata, "media")
	media["duration"], media["fileSize"] = totals.seconds, totals.bytes
	metadata["media"], card["metadata"] = media, metadata
	stripServerFields(card)
	out, err := json.Marshal(card)
	return out, totals, err
}

// stripServerFields removes the card fields Yoto manages itself; an edit does not send
// them back.
func stripServerFields(card map[string]any) {
	for _, field := range []string{"userId", "createdAt", "updatedAt"} {
		delete(card, field)
	}
}

func editedChapters(items []builder.Item, original map[string]map[string]any, used map[string]bool) ([]any, error) {
	next, placed := 1, map[string]bool{}
	chapters := make([]any, 0, len(items))
	for i, it := range items {
		if it.Chapter == "" {
			c, err := newChapter(i+1, it, used, &next)
			if err != nil {
				return nil, err
			}
			chapters = append(chapters, c)
			continue
		}
		m, ok := original[it.Chapter]
		if !ok || placed[it.Chapter] {
			return nil, fmt.Errorf("%w: chapter %d is not on the card", ErrInvalid, i+1)
		}
		placed[it.Chapter] = true
		c, err := editChapter(m, i+1, it)
		if err != nil {
			return nil, err
		}
		chapters = append(chapters, c)
	}
	return chapters, nil
}

// newChapter is a chapter added while editing, with the next key the card does not use.
func newChapter(n int, it builder.Item, used map[string]bool, next *int) (map[string]any, error) {
	ch := builder.Chapter(n, it)
	for ch.Key = fmt.Sprintf("%02d", *next); used[ch.Key]; ch.Key = fmt.Sprintf("%02d", *next) {
		*next++
	}
	used[ch.Key] = true
	raw, err := json.Marshal(ch)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

// editChapter applies an item's title, label and icon to a copy of its original chapter,
// and to its track when the chapter has one track that showed the same title or icon.
func editChapter(original map[string]any, n int, it builder.Item) (map[string]any, error) {
	raw, err := json.Marshal(original)
	if err != nil {
		return nil, err
	}
	c, err := decodeObject(raw)
	if err != nil {
		return nil, err
	}
	tracks := list(c, "tracks")
	var only map[string]any
	if len(tracks) == 1 {
		only, _ = tracks[0].(map[string]any)
	}
	var first map[string]any
	if len(tracks) > 0 {
		first, _ = tracks[0].(map[string]any)
	}
	oldTitle, _ := c["title"].(string)
	shown := strings.TrimSpace(oldTitle)
	if shown == "" && first != nil {
		shown, _ = first["title"].(string)
		shown = strings.TrimSpace(shown)
	}
	if title := strings.TrimSpace(it.Title); title != shown {
		c["title"] = title
		if t, _ := only["title"].(string); only != nil && (strings.TrimSpace(t) == strings.TrimSpace(oldTitle) || strings.TrimSpace(t) == shown) {
			only["title"] = title
		}
	}
	oldLabel, _ := c["overlayLabel"].(string)
	switch label := strings.TrimSpace(it.Label); {
	case label != "":
		c["overlayLabel"] = label
	case plainNumber.MatchString(strings.TrimSpace(oldLabel)):
		c["overlayLabel"] = strconv.Itoa(n) // a numbered chapter is renumbered where it now is
	}
	applyIcon(c, first, only, "icon16x16", it.Icon)
	applyIcon(c, first, only, "iconUrl16x16", it.WebIcon) // the web icon
	replaceSource(c, it)
	return c, rebuildTracks(c, it)
}

// applyIcon changes one display field of a chapter (its static or web icon), and its single
// track's when that showed the same one. The icon the draft showed is the first track's,
// else the chapter's, as draftFromCard read it.
func applyIcon(c, first, only map[string]any, field, icon string) {
	chapterIcon := iconOf(c, field)
	shown := iconOf(first, field)
	if shown == "" {
		shown = chapterIcon
	}
	if icon == shown {
		return
	}
	setIcon(c, field, icon)
	if only != nil && (iconOf(only, field) == "" || iconOf(only, field) == shown) {
		setIcon(only, field, icon)
	}
}

func iconOf(m map[string]any, field string) string {
	display, _ := m["display"].(map[string]any)
	icon, _ := display[field].(string)
	return icon
}

func setIcon(m map[string]any, field, icon string) {
	display := object(m, "display")
	if icon == "" {
		delete(display, field)
	} else {
		display[field] = icon
	}
	m["display"] = display
}

func chapterTotals(chapters []any) cardTotals {
	var t cardTotals
	for _, c := range chapters {
		m, _ := c.(map[string]any)
		for _, tr := range list(m, "tracks") {
			track, _ := tr.(map[string]any)
			t.tracks++
			if kind, _ := track["type"].(string); kind == "stream" {
				continue
			}
			t.seconds += number(track["duration"])
			t.bytes += int64(number(track["fileSize"]))
		}
	}
	return t
}

// decodeObject keeps numbers exactly as Yoto wrote them.
func decodeObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, errors.New("invalid card body")
	}
	return m, nil
}

func object(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return map[string]any{}
}

func list(m map[string]any, key string) []any {
	v, _ := m[key].([]any)
	return v
}

func number(v any) float64 {
	switch n := v.(type) {
	case json.Number:
		f, _ := n.Float64()
		return f
	case float64:
		return n
	case int64:
		return float64(n)
	}
	return 0
}

// reindexSoon reads the household's cards again after a change made here, without waiting
// for the usual interval.
func (s *Service) reindexSoon() {
	s.mu.Lock()
	s.indexTried = time.Time{}
	s.mu.Unlock()
	s.RefreshIndex(true)
}
