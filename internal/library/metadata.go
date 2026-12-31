package library

import "kitandbard/internal/yoto"

// EarliestAdded includes local sighting, family membership and content changes as evidence.
// Content may predate acquisition. The store keeps the minimum across successful syncs.
func EarliestAdded(card yoto.LibraryCard, seen int64) int64 {
	for _, value := range []*int64{card.AddedAt, card.FamilyEntryCreatedAt, card.ChangedAt} {
		if value != nil {
			seen = min(seen, *value)
		}
	}
	return seen
}

// MetadataCard is reusable household metadata. Unlike the Players library card,
// its type cannot carry a last-played timestamp or a player control capability.
type MetadataCard struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	CoverURL    string `json:"cover_url"`
	Author      string `json:"author"`
	Series      string `json:"series"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Duration    *int64 `json:"duration"`
	AddedAt     *int64 `json:"added_at"`
	ChangedAt   *int64 `json:"changed_at"`
}

// MetadataDetail is the persisted shared-library shape after separation.
type MetadataDetail struct {
	Card              MetadataCard         `json:"card"`
	Chapters          []yoto.CardChapter   `json:"chapters"`
	Metadata          []yoto.CardAttribute `json:"metadata"`
	ContentsAvailable bool                 `json:"contents_available"`
	Revision          string               `json:"revision"`
}

// MetadataFromDetail explicitly projects known fields, discarding playback
// dates and unknown cached JSON instead of forwarding a provider card object.
func MetadataFromDetail(detail yoto.CardDetail) MetadataDetail {
	c := detail.Card
	return MetadataDetail{Card: MetadataCard{
		ID: c.ID, Title: c.Title, CoverURL: c.CoverURL, Author: c.Author, Series: c.Series,
		Description: c.Description, Kind: c.Kind, Duration: c.Duration, AddedAt: c.AddedAt, ChangedAt: c.ChangedAt,
	}, Chapters: detail.Chapters, Metadata: detail.Metadata, ContentsAvailable: detail.ContentsAvailable, Revision: detail.Revision}
}
