package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"kitandbard/internal/builder"
	"kitandbard/internal/cardhistory"
	"kitandbard/internal/yoto"
)

var ErrSaveUncertain = errors.New("published card could not be verified; refresh before another edit")

type HistoryStore interface {
	RecordEdition(context.Context, cardhistory.Entry) error
	Editions(context.Context, string) ([]cardhistory.Revision, error)
	Edition(context.Context, string, int64) (json.RawMessage, error)
	HistoryBytes(context.Context) (int64, error)
}

type Timeline struct {
	Editions    []cardhistory.Revision `json:"editions"`
	StoredBytes int64                  `json:"stored_bytes"`
}

func (s *Service) Timeline(ctx context.Context, id string) (Timeline, error) {
	editions, err := s.opts.Store.Editions(ctx, id)
	if err != nil {
		return Timeline{}, err
	}
	size, err := s.opts.Store.HistoryBytes(ctx)
	return Timeline{editions, size}, err
}

type CompareRequest struct {
	Before    int64  `json:"before"`
	After     int64  `json:"after"`
	OtherCard string `json:"other_card"`
}

func (s *Service) compareDocs(ctx context.Context, id string, r CompareRequest) (cardhistory.Document, cardhistory.Document, error) {
	other := r.OtherCard
	if other == "" {
		other = id
	}
	a, err := s.opts.Store.Edition(ctx, id, r.Before)
	if err != nil {
		return nil, nil, err
	}
	b, err := s.opts.Store.Edition(ctx, other, r.After)
	if err != nil {
		return nil, nil, err
	}
	before, err := cardhistory.Read(a, id)
	if err != nil {
		return nil, nil, err
	}
	after, err := cardhistory.Read(b, other)
	return before, after, err
}

func (s *Service) CompareEditions(ctx context.Context, id string, r CompareRequest) (cardhistory.Comparison, error) {
	before, after, err := s.compareDocs(ctx, id, r)
	if err != nil {
		return cardhistory.Comparison{}, err
	}
	return cardhistory.Compare(before, after, r.OtherCard != "" && r.OtherCard != id), nil
}

// Fresh membership is required even if a cached edition or an old draft still exists.
func (s *Service) editableNow(ctx context.Context, id string) (yoto.OwnCardBody, error) {
	if s.opts.Writer == nil {
		return yoto.OwnCardBody{}, ErrNotEditable
	}
	return s.ownedContent(ctx, id)
}

func (s *Service) ownedContent(ctx context.Context, id string) (yoto.OwnCardBody, error) {
	own, err := s.opts.Yoto.OwnCards(ctx)
	if err != nil {
		return yoto.OwnCardBody{}, err
	}
	if !slices.ContainsFunc(own, func(c yoto.OwnCard) bool { return c.ID == id }) {
		return yoto.OwnCardBody{}, ErrNotEditable
	}
	fresh, err := s.opts.Yoto.OwnCardContent(ctx, id)
	if err != nil {
		return fresh, err
	}
	if fresh.Podcast || fresh.ID != id {
		return fresh, ErrNotEditable
	}
	return fresh, nil
}

func (s *Service) observe(ctx context.Context, c yoto.OwnCardBody, source string, from int64) error {
	observed := s.opts.Now().UnixMilli()
	changed := c.UpdatedAt.UnixMilli()
	if source == "studio" || source == "restore" {
		changed = observed
	}
	return s.opts.Store.RecordEdition(ctx, cardhistory.Entry{CardID: c.ID, Body: c.Source, Source: source, ChangedAt: changed, ObservedAt: observed, RestoredFrom: from})
}

// The mutation is sent once. A failed readback leaves the pre-write copy intact.
func (s *Service) writeEdition(ctx context.Context, fresh yoto.OwnCardBody, body []byte, source string, from int64) error {
	if err := s.observe(ctx, fresh, "sync", 0); err != nil {
		return err
	}
	id, err := s.opts.Writer.SaveCardBody(ctx, body)
	if err != nil {
		s.reindexSoon()
		return errors.Join(ErrSaveUncertain, err)
	}
	if id != fresh.ID {
		s.reindexSoon()
		return ErrSaveUncertain
	}
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	got, err := s.opts.Yoto.OwnCardContent(verify, id)
	if err != nil || !verifiedWrite(got.Source, body, id) {
		s.reindexSoon()
		return ErrSaveUncertain
	}
	if err = s.observe(verify, got, source, from); err != nil {
		s.reindexSoon()
		return errors.Join(ErrSaveUncertain, err)
	}
	if err := s.indexBody(verify, yoto.OwnCard{ID: id}, got); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: refresh verified card in current index", "err", err)
		s.reindexSoon()
	}
	return nil
}

func sameEdition(a, b []byte, id string) bool {
	x, e := cardhistory.Read(a, id)
	y, f := cardhistory.Read(b, id)
	if e != nil || f != nil {
		return false
	}
	ax, e := cardhistory.Encode(x)
	by, f := cardhistory.Encode(y)
	return e == nil && f == nil && bytes.Equal(ax, by)
}

// RestoreEdition rebuilds exclusively from stored versions and freshly read content.
// Only the preview digest and the selected change IDs cross the write boundary.
func (s *Service) RestoreEdition(ctx context.Context, id string, r cardhistory.Selection, apply bool) (cardhistory.Preview, error) {
	s.publish.Lock()
	defer s.publish.Unlock()
	base, target, err := s.compareDocs(ctx, id, CompareRequest{Before: r.Against, After: r.From})
	if err != nil {
		return cardhistory.Preview{}, err
	}
	fresh, err := s.editableNow(ctx, id)
	if err != nil {
		return cardhistory.Preview{}, err
	}
	if err = s.observe(ctx, fresh, "sync", 0); err != nil {
		return cardhistory.Preview{}, err
	}
	live, err := cardhistory.Read(fresh.Source, id)
	if err != nil {
		return cardhistory.Preview{}, err
	}
	p, err := cardhistory.PreviewRestore(base, target, live, r)
	if err != nil {
		return p, ErrInvalid
	}
	if apply {
		if err := validatePreview(r, p); err != nil {
			return p, err
		}
	}
	if slices.ContainsFunc(p.Changes, func(c cardhistory.Change) bool { return c.Blocked }) {
		return p, nil
	}
	body, err := s.restoreBody(p, id, r.Whole)
	if err != nil {
		return p, err
	}
	if !apply {
		return p, nil
	}
	if sameEdition(fresh.Source, body, id) {
		return p, nil
	}
	err = s.writeEdition(ctx, fresh, body, "restore", r.From)
	s.reindexSoon()
	return p, err
}

func validatePreview(r cardhistory.Selection, p cardhistory.Preview) error {
	if r.Expected == "" || p.Expected != r.Expected {
		return ErrCardChanged
	}
	for _, ch := range p.Changes {
		if ch.Blocked || ch.Conflict && !r.AcceptConflicts {
			return ErrCardChanged
		}
	}
	return nil
}

func (s *Service) restoreBody(p cardhistory.Preview, id string, whole bool) ([]byte, error) {
	doc := p.Body
	doc["cardId"] = id
	chapters := list(object(doc, "content"), "chapters")
	if len(chapters) == 0 {
		return nil, ErrNotEditable
	}
	if err := validateRestoredChapters(chapters, s.limits); err != nil {
		return nil, err
	}
	total := chapterTotals(chapters)
	if total.over(s.limits) {
		return nil, builder.Problems{{Code: builder.CodeCardFull}}
	}
	if !whole && slices.ContainsFunc(p.Changes, affectsTotals) {
		meta := object(doc, "metadata")
		media := object(meta, "media")
		media["fileSize"] = total.bytes
		media["duration"] = total.seconds
		meta["media"] = media
		doc["metadata"] = meta
	}
	return cardhistory.Encode(doc)
}

func affectsTotals(c cardhistory.Change) bool {
	if c.Category == "audio" || c.Category == "chapters" || c.Category == "tracks" {
		return true
	}
	return len(c.Path) == 3 && c.Path[0] == "metadata" && c.Path[1] == "media"
}

func validateRestoredChapters(chapters []any, limits builder.Limits) error {
	seen := map[string]bool{}
	for _, v := range chapters {
		chapter, _ := v.(map[string]any)
		if !uniqueKey(chapter, seen) {
			return ErrInvalid
		}
		if err := validateRestoredTracks(list(chapter, "tracks"), limits); err != nil {
			return err
		}
	}
	return nil
}

func uniqueKey(row map[string]any, seen map[string]bool) bool {
	key, _ := row["key"].(string)
	if key == "" || seen[key] {
		return false
	}
	seen[key] = true
	return true
}

func validateRestoredTracks(rows []any, limits builder.Limits) error {
	tracks := map[string]bool{}
	for _, v := range rows {
		t, _ := v.(map[string]any)
		if !uniqueKey(t, tracks) {
			return ErrInvalid
		}
		if t["type"] == "stream" {
			delete(t, "duration")
			delete(t, "fileSize")
		}
		if url, _ := t["trackUrl"].(string); url == "" {
			return ErrNotEditable
		}
		if number(t["duration"]) > limits.TrackSeconds || (limits.UploadBytes > 0 && int64(number(t["fileSize"])) > limits.UploadBytes) {
			return ErrInvalid
		}
	}
	return nil
}
