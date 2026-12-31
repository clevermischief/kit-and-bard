package storage

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/tenantdb"
)

func exportOwnerFixture(t *testing.T) (*database, *database) {
	t.Helper()
	snapshot, root := frozenPreparationFixture(t, "instance_export.sql")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, root); err != nil {
		t.Fatal(err)
	}
	open := func(owner string) *database {
		db, err := openDatabase(t.Context(), filepath.Join(root, owner+".db"))
		if err != nil {
			t.Fatal(err)
		}
		db.read.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.close(context.Background()) })
		return db
	}
	return open("library"), open("players")
}

func TestOwnerExportPinsAndDisclosesIndependentSnapshots(t *testing.T) {
	t.Parallel()
	library, players := exportOwnerFixture(t)
	source := ownerExports{library: library.read, players: players.read}
	calls := 0
	now := func() time.Time {
		calls++
		if calls == 3 { // Players anchored; Library not yet anchored.
			hideExportPlayer(t, players)
			changeExportNote(t, library, 1, "Before Library anchor")
		}
		if calls == 4 { // Both snapshots pinned; commits must not change either.
			changeExportNote(t, library, 2, "After Library anchor")
		}
		return exportClock().Add(time.Duration(calls) * time.Millisecond)
	}
	selected := []string{"players.history", "shared.card_preferences"}
	raw, err := instanceexport.New(source, now, "test").Export(t.Context(), instanceexport.Selection{Scope: "combined", Sections: selected})
	var bundle instanceexport.Bundle
	if err != nil || json.Unmarshal(raw, &bundle) != nil {
		t.Fatal(err)
	}
	if bundle.Manifest.Consistency != instanceexport.OwnerConsistency || len(bundle.Manifest.OwnerSnapshots) != 2 {
		t.Fatal("independent boundaries missing")
	}
	var history []instanceexport.HistoryRecord
	var preferences []instanceexport.LibraryPreferenceRecord
	if json.Unmarshal(bundle.Sections[selected[0]], &history) != nil || len(history) != 1 || json.Unmarshal(bundle.Sections[selected[1]], &preferences) != nil || preferences[0].Notes != "Before Library anchor" {
		t.Fatal("owner snapshot changed after anchoring")
	}
	next, err := source.ExportSnapshot(t.Context(), selected, exportClock)
	if err != nil || string(next.Sections["players.history"]) != "[]" {
		t.Fatal("later export did not observe changed visibility", err)
	}
}

func TestOwnerExportReadsOnlySelectedEnabledStores(t *testing.T) {
	t.Parallel()
	library, players := exportOwnerFixture(t)
	if err := players.read.Close(); err != nil {
		t.Fatal(err)
	}
	source := ownerExports{library: library.read, players: players.read}
	snapshot, err := source.ExportSnapshot(t.Context(), []string{"shared.library"}, exportClock)
	if err != nil || len(snapshot.OwnerSnapshots) != 1 || snapshot.OwnerSnapshots[0].Owner != "shared" {
		t.Fatal("shared export accessed unneeded Players reader", err)
	}
	libraryOnly := ownerExports{library: library.read}
	if _, err := libraryOnly.ExportSnapshot(t.Context(), []string{"players.remember_settings"}, func() time.Time { t.Fatal("unavailable section reached snapshot work"); return time.Time{} }); !errors.Is(err, instanceexport.ErrSelection) {
		t.Fatal("unavailable state was accepted", err)
	}
	if !reflect.DeepEqual(libraryOnly.ExportCatalog().EnabledModules, []string{"shared"}) {
		t.Fatal("library-only capability advertised Players")
	}
	// Pin failure after opening Players must release its sole reader connection.
	library2, players2 := exportOwnerFixture(t)
	if err := library2.read.Close(); err != nil {
		t.Fatal(err)
	}
	source2 := ownerExports{library: library2.read, players: players2.read}
	if snapshot, err := source2.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock); err == nil || snapshot.Sections != nil {
		t.Fatal("failed metadata snapshot returned partial data")
	}
	snapshot, err = source2.ExportSnapshot(t.Context(), []string{"players.preferences"}, exportClock)
	if err != nil || len(snapshot.OwnerSnapshots) != 1 || snapshot.OwnerSnapshots[0].Owner != "players" {
		t.Fatal("pin failure leaked Players reader or Players-only export read Library", err)
	}
}

func TestOwnerExportCancellationReleasesPinnedReaders(t *testing.T) {
	t.Parallel()
	library, players := exportOwnerFixture(t)
	source := ownerExports{library: library.read, players: players.read}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	now := func() time.Time {
		calls++
		if calls == 3 {
			cancel() // Cancel after Players pinned, before Library begins.
		}
		return exportClock()
	}
	if snapshot, err := source.ExportSnapshot(ctx, []string{"players.history"}, now); !errors.Is(err, context.Canceled) || snapshot.Sections != nil {
		t.Fatal("cancellation returned partial data", err)
	}
	if _, err := source.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock); err != nil {
		t.Fatal("cancellation leaked a pinned reader", err)
	}
}

func hideExportPlayer(t *testing.T, db *database) {
	t.Helper()
	_, err := tenantdb.New(db.write).SetPlayerPreference(t.Context(), tenantdb.SetPlayerPreferenceParams{DeviceID: "visible", Hidden: 1})
	if err != nil {
		t.Fatal(err)
	}
}

func changeExportNote(t *testing.T, db *database, revision int64, note string) {
	t.Helper()
	_, err := tenantdb.New(db.write).SaveAnnotation(t.Context(), tenantdb.SaveAnnotationParams{CardID: "CardA", Notes: note, ExpectedRevision: revision, Visibility: "archived"})
	if err != nil {
		t.Fatal(err)
	}
}
