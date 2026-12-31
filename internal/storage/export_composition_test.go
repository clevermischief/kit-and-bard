package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

func TestExportQueriesComposePhysicallySeparateOwners(t *testing.T) {
	t.Parallel()
	snapshot, root := frozenPreparationFixture(t, "instance_export.sql", "separation_details.sql", "export_composition.sql")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, root); err != nil {
		t.Fatal(err)
	}
	combined, err := openFrozenSnapshot(t.Context(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = combined.Close() })
	library := reportDatabase(t, filepath.Join(root, "library.db"), declaredSchema("library"))
	players := reportDatabase(t, filepath.Join(root, "players.db"), declaredSchema("players"))
	separate := exportReaders{library: librarydb.New(library), players: playersdb.New(players)}
	original := exportReaders{library: librarydb.New(combined), players: playersdb.New(combined)}
	for _, id := range allExportSections() {
		want, err := exportSection(t.Context(), original, id, instanceexport.MaxBytes, exportClock().UnixMilli())
		if err != nil {
			t.Fatal(id, err)
		}
		got, err := exportSection(t.Context(), separate, id, instanceexport.MaxBytes, exportClock().UnixMilli())
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(id, "separate owners changed export", err)
		}
		if bytes.Contains(got, []byte(`\u003c`)) || bytes.Contains(got, []byte(`\u0026`)) {
			t.Fatal("composition HTML-escaped export text", id)
		}
		assertComposedExport(t, id, got)
	}
}

func assertComposedExport(t *testing.T, id string, raw json.RawMessage) {
	t.Helper()
	switch id {
	case "players.bookmarks":
		assertComposedBookmarks(t, raw)
	case "players.remember_settings":
		assertComposedRemember(t, raw)
	case "players.history":
		assertComposedHistory(t, raw)
	}
}

func assertComposedBookmarks(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var rows []instanceexport.BookmarkRecord
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 || rows[0].ID != "visible-point" || rows[0].CardTitle != "Story <&>" {
		t.Fatal("filtered first page hid later eligible archived-card bookmark", err)
	}
}

func assertComposedRemember(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var rows []instanceexport.RememberSettingRecord
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 515 || !rows[0].RememberPosition || rows[1].RememberPosition || rows[514].RememberPosition {
		t.Fatal("Remember pagination lost membership or saved/default values", err)
	}
}

func assertComposedHistory(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var rows []instanceexport.HistoryRecord
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 516 {
		t.Fatal("History pages or visibility changed", err)
	}
	titles := make(map[string]string)
	for _, row := range rows {
		titles[row.ID] = row.CardTitle
	}
	if titles["retained-history"] != "Retained library title" || titles["fallback-history"] != "Players fallback" {
		t.Fatal("History retained-library precedence or Players fallback changed")
	}
}

func TestExportCompositionFailureReturnsNoPartialSection(t *testing.T) {
	t.Parallel()
	snapshot, root := frozenPreparationFixture(t, "instance_export.sql")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, root); err != nil {
		t.Fatal(err)
	}
	playerDB := reportDatabase(t, filepath.Join(root, "players.db"), declaredSchema("players"))
	// Deliberately provide a non-library schema as the metadata reader.
	q := exportReaders{players: playersdb.New(playerDB), library: librarydb.New(playerDB)}
	for _, id := range []string{"players.history", "players.bookmarks", "players.remember_settings"} {
		raw, err := exportSection(t.Context(), q, id, instanceexport.MaxBytes, exportClock().UnixMilli())
		if err == nil || raw != nil {
			t.Fatal(id, "metadata failure returned partial data")
		}
	}
	// Empty metadata selections need no library access.
	rows, err := enrichExportHistory(t.Context(), nil, []string{`{"id":"untitled","card_id":""}`})
	if err != nil || len(rows) != 1 {
		t.Fatal("History without card IDs accessed Library", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if rows, err := enrichExportHistory(ctx, nil, nil); !errors.Is(err, context.Canceled) || rows != nil {
		t.Fatal("canceled enrichment returned partial data", err)
	}
}
