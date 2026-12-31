package storage

import (
	"context"
	"database/sql"
	"strings"

	"kitandbard/internal/players"
	"kitandbard/internal/storage/playersdb"
)

// LoadPlayers returns one consistent snapshot of preferences and history.
func (s *Store) LoadPlayers(ctx context.Context) (players.Collection, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return players.Collection{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := loadPlayers(ctx, playersdb.New(tx))
	if err != nil {
		return players.Collection{}, err
	}
	return result, tx.Commit()
}

func loadPlayers(ctx context.Context, q *playersdb.Queries) (players.Collection, error) {
	revision, err := q.PlayerRevision(ctx)
	if err != nil {
		return players.Collection{}, err
	}
	rows, err := q.ListStoredPlayers(ctx)
	if err != nil {
		return players.Collection{}, err
	}
	result := players.Collection{Revision: revision, Players: make([]players.Record, 0, len(rows))}
	for _, row := range rows {
		result.Players = append(result.Players, players.Record{
			ID: row.DeviceID, Name: row.Name, Model: row.ProductType, Alias: row.Alias,
			ShellColour:   row.ShellColour,
			HistoryPaused: row.HistoryPaused != 0, HistoryRevision: row.HistoryRevision,
			SortOrder: row.SortOrder, Hidden: row.Hidden != 0, Active: row.Active != 0,
			LastCardID: row.LastCardID, LastCardVersion: row.LastCardVersionYoto, ObservedAt: row.ObservedAt,
			Battery: optionalInt(row.Battery), Volume: optionalInt(row.Volume), Charging: optionalBool(row.Charging),
		})
	}
	return result, nil
}

// SavePlayerSnapshots atomically updates membership and historical readings.
// Preferences are never overwritten by the collector's older copy.
func (s *Store) SavePlayerSnapshots(ctx context.Context, records []players.Record) error {
	if !validPlayerRecords(records) {
		return players.ErrInvalid
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	previous, err := loadPlayers(ctx, q)
	if err != nil {
		return err
	}
	if err := q.DeactivatePlayers(ctx); err != nil {
		return err
	}
	for _, record := range records {
		if err := q.SavePlayerSnapshot(ctx, playersdb.SavePlayerSnapshotParams{
			DeviceID: record.ID, Name: record.Name, ProductType: record.Model,
			LastCardID: record.LastCardID, LastCardVersionYoto: record.LastCardVersion, Battery: nullableInt(record.Battery),
			Volume: nullableInt(record.Volume), Charging: nullableBool(record.Charging), ObservedAt: record.ObservedAt,
		}); err != nil {
			return err
		}
	}
	if !samePlayerMembership(previous.Players, records) {
		if err := q.BumpPlayerRevision(ctx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PutPlayerPreferences rejects stale tabs and saves the complete display order
// in one transaction. A failed validation or write leaves every row unchanged.
func (s *Store) PutPlayerPreferences(ctx context.Context, change players.Change) (players.Collection, error) {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return players.Collection{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	current, err := loadPlayers(ctx, q)
	if err != nil {
		return players.Collection{}, err
	}
	change, err = players.ValidateChange(current, change)
	if err != nil {
		return players.Collection{}, err
	}
	claimed, err := q.ClaimPlayerRevision(ctx, change.Revision)
	if err != nil {
		return players.Collection{}, err
	}
	if claimed != 1 {
		return players.Collection{}, players.ErrConflict
	}
	for index, pref := range change.Players {
		if err := savePlayerPreference(ctx, q, pref, int64(index)); err != nil {
			return players.Collection{}, err
		}
	}
	result, err := loadPlayers(ctx, q)
	if err != nil {
		return players.Collection{}, err
	}
	return result, tx.Commit()
}

func savePlayerPreference(ctx context.Context, q *playersdb.Queries, pref players.Preference, order int64) error {
	changed, err := q.SetPlayerPreference(ctx, playersdb.SetPlayerPreferenceParams{
		DeviceID: pref.ID, Alias: pref.Alias, Hidden: boolInt(pref.Hidden), SortOrder: order,
		ShellColour: *pref.ShellColour, HistoryPaused: boolInt(*pref.HistoryPaused),
	})
	if err != nil {
		return err
	}
	if changed != 1 {
		return players.ErrConflict
	}
	return nil
}

func samePlayerMembership(previous, current []players.Record) bool {
	ids := make(map[string]bool)
	for _, record := range previous {
		if record.Active {
			ids[record.ID] = true
		}
	}
	if len(ids) != len(current) {
		return false
	}
	for _, record := range current {
		if !ids[record.ID] {
			return false
		}
	}
	return true
}

func validPlayerRecords(records []players.Record) bool {
	if len(records) > 100 {
		return false
	}
	seen := make(map[string]bool)
	for _, record := range records {
		if record.ID == "" || len(record.ID) > 128 || strings.ContainsAny(record.ID, "/+#\x00") || seen[record.ID] {
			return false
		}
		seen[record.ID] = true
	}
	return true
}

func nullableInt(value *int64) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *value, Valid: true}
}

func nullableBool(value *bool) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: boolInt(*value), Valid: true}
}

func optionalInt(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

func optionalBool(value sql.NullInt64) *bool {
	if !value.Valid {
		return nil
	}
	result := value.Int64 != 0
	return &result
}

func boolInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}
