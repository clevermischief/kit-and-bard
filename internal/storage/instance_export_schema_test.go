package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

func TestInstanceExportQueriesMatchVersionOneRecordSchemas(t *testing.T) {
	t.Parallel()
	snapshot, err := exportFixture(t).ExportSnapshot(t.Context(), allExportSections(), exportClock)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]any{
		"players.battery_settings": instanceexport.BatterySettingsRecord{}, "players.battery": instanceexport.BatteryRecord{}, "players.settings": instanceexport.RetentionRecord{}, "players.diagnostics": instanceexport.DiagnosticsRecord{},
		"players.preferences": instanceexport.PlayerPreferenceRecord{}, "shared.card_preferences": instanceexport.LibraryPreferenceRecord{}, "players.remember_settings": instanceexport.RememberSettingRecord{},
		"shared.library": instanceexport.LibraryRecord{}, "players.history": instanceexport.HistoryRecord{}, "players.bookmarks": instanceexport.BookmarkRecord{},
	}
	for id, schema := range schemas {
		var rows []json.RawMessage
		if err := json.Unmarshal(snapshot.Sections[id], &rows); err != nil || len(rows) == 0 {
			t.Fatal(id, err)
		}
		for _, row := range rows {
			assertExportRecordSchema(t, row, schema)
		}
	}
}

func assertExportRecordSchema(t *testing.T, row json.RawMessage, schema any) {
	t.Helper()
	typeOf := reflect.TypeOf(schema)
	decoder := json.NewDecoder(bytes.NewReader(row))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(reflect.New(typeOf).Interface()); err != nil {
		t.Fatal(typeOf, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(row, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != typeOf.NumField() {
		t.Fatal(typeOf, "missing field")
	}
	for i := range typeOf.NumField() {
		if _, ok := fields[typeOf.Field(i).Tag.Get("json")]; !ok {
			t.Fatal(typeOf.Field(i).Name)
		}
	}
}

func TestInstanceExportLimitsBeforeProducingPartialSection(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	q := playersdb.New(store.tenant.read)
	if _, err := exportSection(t.Context(), exportReaders{players: q, library: librarydb.New(store.tenant.read)}, "players.history", 50, exportClock().UnixMilli()); !errors.Is(err, instanceexport.ErrTooLarge) {
		t.Fatal(err)
	}
	buffer := exportBuffer{raw: []byte{'['}, section: "players.history", count: instanceexport.MaxRows, remaining: instanceexport.MaxBytes}
	if err := buffer.append(t.Context(), []string{`{"id":"next"}`}); !errors.Is(err, instanceexport.ErrTooLarge) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	snapshotClock := func() time.Time { cancel(); return exportClock() }
	if _, err := store.ExportSnapshot(ctx, []string{"players.history"}, snapshotClock); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Canceled readers release their transaction, so a later export can proceed.
	if _, err := store.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock); err != nil {
		t.Fatal(err)
	}
}
