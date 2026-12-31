package storage

import (
	"context"
	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"unicode/utf8"
)

// LoadLibraryContents reads only sanitized titles. It never fetches upstream.
func (s *Store) LoadLibraryContents(ctx context.Context, unknownVersion int64) (library.ContentIndex, error) {
	q := librarydb.New(s.tenant.read)
	rows, err := q.LibraryContentTitles(ctx, unknownVersion)
	if err != nil {
		return library.ContentIndex{}, err
	}
	count, err := q.CountCurrentCardDetails(ctx, unknownVersion)
	if err != nil {
		return library.ContentIndex{}, err
	}
	result := library.ContentIndex{Titles: []library.ContentTitle{}, IndexedCards: count}
	size := 0
	for _, row := range rows {
		if len(result.Titles) >= 50000 || size+len(row.Title) > 8<<20 {
			result.Truncated = true
			break
		}
		if row.Chapter < 1 || row.Track < 0 || len(row.Title) > 512 || !utf8.ValidString(row.Title) {
			continue
		}
		size += len(row.Title)
		result.Titles = append(result.Titles, library.ContentTitle{CardID: row.CardID, Chapter: row.Chapter, Track: row.Track, Title: row.Title})
	}
	return result, nil
}
