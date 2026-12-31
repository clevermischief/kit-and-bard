package storage

import (
	"bytes"
	"context"
	"encoding/json"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
)

type exportResultPage struct {
	rows  []string
	after string
	count int
}

// Keep the source cursor/count even when enrichment removes every bookmark on
// a page. Filtering must not stop the export or repeat the same candidate page.
func readExportPage(ctx context.Context, q exportReaders, request exportPageRequest) (exportResultPage, error) {
	rows, err := exportPage(ctx, q, request)
	if err != nil {
		return exportResultPage{}, err
	}
	page := exportResultPage{rows: rows, after: request.after, count: len(rows)}
	for _, row := range rows {
		if len(row) > 32768 {
			return exportResultPage{}, instanceexport.ErrTooLarge
		}
	}
	if len(rows) > 0 {
		page.after, err = exportCursor(request.id, rows[len(rows)-1])
		if err != nil {
			return exportResultPage{}, err
		}
	}
	switch request.id {
	case "players.history":
		page.rows, err = enrichExportHistory(ctx, q.library, rows)
	case "players.bookmarks":
		page.rows, err = enrichExportBookmarks(ctx, q.library, rows)
	}
	return page, err
}

func exportRememberPage(ctx context.Context, q exportReaders, after string) ([]string, error) {
	cards, err := q.library.ExportCurrentCards(ctx, after)
	if err != nil {
		return nil, err
	}
	records := make([]instanceexport.RememberSettingRecord, 0, len(cards))
	for _, card := range cards {
		records = append(records, instanceexport.RememberSettingRecord{CardID: card.CardID, Title: card.Title})
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return nil, err
	}
	return q.players.ExportRememberSettings(ctx, string(raw))
}

// Queries receive at most one page of IDs, after Players visibility filtering.
// Missing history metadata keeps the Players title fallback; bookmarks require
// current library membership, including archived cards, as in the original join.
func enrichExportHistory(ctx context.Context, q *librarydb.Queries, rows []string) ([]string, error) {
	records := make([]instanceexport.HistoryRecord, len(rows))
	ids := make([]string, 0, len(rows))
	for i, raw := range rows {
		if err := json.Unmarshal([]byte(raw), &records[i]); err != nil {
			return nil, err
		}
		if records[i].CardID != "" {
			ids = append(ids, records[i].CardID)
		}
	}
	metadata, err := exportMetadata(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(rows))
	for _, record := range records {
		if card, ok := metadata[record.CardID]; ok {
			record.CardTitle = card.Title
		}
		raw, err := exportRecord(record)
		if err != nil {
			return nil, err
		}
		result = append(result, raw)
	}
	return result, nil
}

func enrichExportBookmarks(ctx context.Context, q *librarydb.Queries, rows []string) ([]string, error) {
	records := make([]instanceexport.BookmarkRecord, len(rows))
	ids := make([]string, 0, len(rows))
	for i, raw := range rows {
		if err := json.Unmarshal([]byte(raw), &records[i]); err != nil {
			return nil, err
		}
		ids = append(ids, records[i].CardID)
	}
	metadata, err := exportMetadata(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(rows))
	for _, record := range records {
		card, ok := metadata[record.CardID]
		if !ok || card.CurrentMember != 1 {
			continue
		}
		record.CardTitle = card.Title
		raw, err := exportRecord(record)
		if err != nil {
			return nil, err
		}
		result = append(result, raw)
	}
	return result, nil
}

func exportMetadata(ctx context.Context, q *librarydb.Queries, ids []string) (map[string]librarydb.ExportCardMetadataRow, error) {
	metadata := make(map[string]librarydb.ExportCardMetadataRow)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return metadata, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	cards, err := q.ExportCardMetadata(ctx, string(raw))
	if err != nil {
		return nil, err
	}
	for _, card := range cards {
		metadata[card.CardID] = card
	}
	return metadata, nil
}

// Preserve the format contract for free text when composing known-field records.
func exportRecord(record any) (string, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(record); err != nil {
		return "", err
	}
	return string(bytes.TrimSuffix(output.Bytes(), []byte{'\n'})), nil
}
