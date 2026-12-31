package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"kitandbard/internal/diagnostics"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

// ExportSnapshot reads only the household DB in one pinned WAL transaction.
// No query touches accounts, sessions, auth, config journals or catalog.db.
func (s *Store) ExportSnapshot(ctx context.Context, selected []string, now func() time.Time) (instanceexport.Snapshot, error) {
	// Revalidate here too so alternate callers cannot select an arbitrary setting.
	if err := (instanceexport.Selection{Scope: "combined", Sections: selected}).Validate(); err != nil {
		return instanceexport.Snapshot{}, err
	}
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return instanceexport.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := exportReaders{players: playersdb.New(tx), library: librarydb.New(tx)}
	if err := q.anchor(ctx, selected); err != nil {
		return instanceexport.Snapshot{}, err
	}
	snapshot := instanceexport.Snapshot{StartedAt: now().UnixMilli(), Sections: make(map[string]json.RawMessage)}
	remaining := instanceexport.MaxBytes - (64 << 10) // Reserve manifest and envelope space.
	for _, id := range selected {
		raw, err := exportSection(ctx, q, id, remaining, snapshot.StartedAt)
		if err != nil {
			return instanceexport.Snapshot{}, err
		}
		snapshot.Sections[id] = raw
		remaining -= len(raw)
	}
	if err := tx.Commit(); err != nil {
		return instanceexport.Snapshot{}, err
	}
	snapshot.CompletedAt = now().UnixMilli()
	return snapshot, nil
}

func exportSection(ctx context.Context, q exportReaders, id string, remaining int, now int64) (json.RawMessage, error) {
	if id == "players.settings" || id == "players.diagnostics" {
		return exportSetting(ctx, q.players, id)
	}
	if id == "players.battery_settings" {
		config, err := q.players.ReportBatteryConfig(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal([]instanceexport.BatterySettingsRecord{{Enabled: config.Enabled == 1, RetentionDays: config.RetentionDays, CardContext: config.CardContext == 1}})
	}
	buffer := exportBuffer{raw: []byte{'['}, section: id, remaining: remaining}
	scanned := 0
	for {
		page, err := readExportPage(ctx, q, exportPageRequest{id: id, after: buffer.after, now: now})
		if err != nil {
			return nil, err
		}
		scanned += page.count
		if scanned > instanceexport.MaxRows {
			return nil, instanceexport.ErrTooLarge
		}
		if err := buffer.append(ctx, page.rows); err != nil {
			return nil, err
		}
		buffer.after = page.after
		if page.count < 256 {
			break
		}
	}
	return append(buffer.raw, ']'), nil
}

type exportBuffer struct {
	raw       []byte
	section   string
	after     string
	count     int
	remaining int
}

func (b *exportBuffer) append(ctx context.Context, rows []string) error {
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.count >= instanceexport.MaxRows || len(row) > 32768 || len(b.raw)+len(row)+2 > b.remaining {
			return instanceexport.ErrTooLarge
		}
		key, err := exportCursor(b.section, row)
		if err != nil {
			return err
		}
		if key <= b.after {
			return errors.New("invalid export cursor")
		}
		if b.count > 0 {
			b.raw = append(b.raw, ',')
		}
		b.raw = append(b.raw, row...)
		b.count++
		b.after = key
	}
	return nil
}

type exportPageRequest struct {
	id, after string
	now       int64
}

func exportPage(ctx context.Context, q exportReaders, page exportPageRequest) ([]string, error) {
	after := page.after
	switch page.id {
	case "players.preferences":
		return q.players.ExportPlayerPreferences(ctx, after)
	case "shared.library":
		return q.library.ExportLibrary(ctx, after)
	case "shared.card_preferences":
		return q.library.ExportCardPreferences(ctx, after)
	case "players.remember_settings":
		return exportRememberPage(ctx, q, after)
	case "players.history":
		return q.players.ExportHistory(ctx, after)
	case "players.bookmarks":
		return q.players.ExportBookmarks(ctx, after)
	case "players.battery":
		return q.players.ExportBatteryRows(ctx, playersdb.ExportBatteryRowsParams{AfterKey: after, Now: page.now})
	case "players.listeners":
		return q.players.ExportListeners(ctx, after)
	case "players.card_ratings":
		return q.players.ExportCardRatings(ctx, after)
	case "players.listening_days":
		return q.players.ExportListeningDays(ctx, after)
	case "players.listening_finishes":
		return q.players.ExportListeningFinishes(ctx, after)
	case "players.api_keys":
		return q.players.ExportKeys(ctx, after)
	default:
		return nil, instanceexport.ErrSelection
	}
}

func exportCursor(section, raw string) (string, error) {
	var keys struct {
		ID       string `json:"id"`
		PlayerID string `json:"player_id"`
		CardID   string `json:"card_id"`
	}
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		return "", err
	}
	if section == "players.preferences" {
		return keys.PlayerID, nil
	}
	if section == "shared.library" || section == "shared.card_preferences" || section == "players.remember_settings" || section == "players.card_ratings" {
		return keys.CardID, nil
	}
	return keys.ID, nil
}

func exportSetting(ctx context.Context, q *playersdb.Queries, id string) (json.RawMessage, error) {
	key := "history.retention_days"
	if id == "players.diagnostics" {
		key = "diagnostics"
	}
	raw, err := q.ExportSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return json.RawMessage("[]"), nil
	}
	if err != nil {
		return nil, err
	}
	if id == "players.settings" {
		var days int
		if json.Unmarshal([]byte(raw), &days) != nil || days < 1 || days > 3650 {
			return nil, errors.New("invalid saved retention")
		}
		return json.Marshal([]instanceexport.RetentionRecord{{HistoryRetentionDays: days}})
	}
	var config diagnostics.Config
	if json.Unmarshal([]byte(raw), &config) != nil || config.Validate() != nil {
		return nil, errors.New("invalid saved diagnostics")
	}
	// Decode into known fields and re-encode; unknown JSON keys are never exported.
	return json.Marshal([]instanceexport.DiagnosticsRecord{{Enabled: config.Enabled, IntervalMinutes: config.IntervalMinutes,
		Resolvers: config.Resolvers, Notices: config.Notices, QuietStart: config.QuietStart, QuietEnd: config.QuietEnd}})
}

type exportReaders struct {
	players *playersdb.Queries
	library *librarydb.Queries
}

func (r exportReaders) anchor(ctx context.Context, selected []string) error {
	for _, id := range selected {
		if strings.HasPrefix(id, "players.") {
			_, err := r.players.ExportSnapshotAnchor(ctx)
			return err
		}
	}
	_, err := r.library.ExportLibraryAnchor(ctx)
	return err
}

// ExportCatalog describes the current combined runtime's export capabilities.
func (s *Store) ExportCatalog() instanceexport.ExportCatalog { return instanceexport.Catalog() }
