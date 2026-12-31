package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/yoto"
)

// storedDetail keeps the card body exactly as read beside its projection.
// The body is server-side only: yoto.CardDetail never serialises Source.
type storedDetail struct {
	yoto.CardDetail
	Source json.RawMessage `json:"source,omitempty"`
	// SourceOmitted marks a body too large to keep, so it is not refetched forever.
	SourceOmitted bool `json:"source_omitted,omitempty"`
}

type storedMetadata struct {
	library.MetadataDetail
	Source        json.RawMessage `json:"source,omitempty"`
	SourceOmitted bool            `json:"source_omitted,omitempty"`
}

// CachedCardDetail treats a row saved without a source as a miss, so the
// library warmer reads each such card once more and keeps every upstream field.
func (s *Store) CachedCardDetail(ctx context.Context, id string, version int64) (yoto.CardDetail, bool, error) {
	body, err := librarydb.New(s.tenant.read).CachedCardDetail(ctx, librarydb.CachedCardDetailParams{CardID: id, Version: version})
	if errors.Is(err, sql.ErrNoRows) {
		return yoto.CardDetail{}, false, nil
	}
	if err != nil {
		return yoto.CardDetail{}, false, err
	}
	var stored storedDetail
	if len(body) > 2<<20 || json.Unmarshal([]byte(body), &stored) != nil || stored.Card.ID != id || (len(stored.Source) == 0 && !stored.SourceOmitted) {
		return yoto.CardDetail{}, false, nil
	}
	stored.CardDetail.Source = stored.Source
	// Rows saved without artwork metadata lack player labels; the kept body has them.
	if chapters, ok := yoto.DetailChaptersFromSource(stored.Source); ok && len(chapters) == len(stored.Chapters) {
		stored.Chapters = chapters
	}
	return stored.CardDetail, true, nil
}

func (s *Store) SaveCardDetail(ctx context.Context, id string, version int64, detail yoto.CardDetail) error {
	if !yoto.ValidCardID(id) || detail.Card.ID != id || !yoto.ValidCardTitle(detail.Card.Title) {
		return errors.New("invalid card detail")
	}
	if len(detail.Source) > 0 && !json.Valid(detail.Source) {
		return errors.New("invalid card source")
	}
	body, err := storedDetailBody(s.owner, detail, detail.Source)
	if err == nil && len(body) > 2<<20 {
		body, err = storedDetailBody(s.owner, detail, nil)
	}
	if err != nil || len(body) > 2<<20 {
		return errors.New("invalid card detail")
	}
	return librarydb.New(s.tenant.write).SaveCardDetail(ctx, librarydb.SaveCardDetailParams{CardID: id, Version: version, Body: string(body)})
}

func storedDetailBody(owner string, detail yoto.CardDetail, source json.RawMessage) ([]byte, error) {
	omitted := len(source) == 0
	if owner == "library" {
		return json.Marshal(storedMetadata{MetadataDetail: library.MetadataFromDetail(detail), Source: source, SourceOmitted: omitted})
	}
	return json.Marshal(storedDetail{CardDetail: detail, Source: source, SourceOmitted: omitted})
}
