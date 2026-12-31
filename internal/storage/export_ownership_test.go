package storage

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
)

func TestSharedPreferenceExportNeedsNoPlayersSchemaOrSettingDefault(t *testing.T) {
	t.Parallel()
	snapshot, root := preparationFixture(t)
	if _, err := PrepareOwnerStores(t.Context(), snapshot, root); err != nil {
		t.Fatal(err)
	}
	db := reportDatabase(t, filepath.Join(root, "library.db"), declaredSchema("library"))
	readers := exportReaders{library: librarydb.New(db)} // No Players reader exists.
	selected := []string{"shared.card_preferences"}
	if err := readers.anchor(t.Context(), selected); err != nil {
		t.Fatal("shared export tried to anchor in Players", err)
	}
	raw, err := exportSection(t.Context(), readers, selected[0], instanceexport.MaxBytes, exportClock().UnixMilli())
	if err != nil || bytes.Contains(raw, []byte("remember_position")) {
		t.Fatal("shared export touched Players or manufactured a Remember default", err)
	}
	var records []instanceexport.LibraryPreferenceRecord
	if json.Unmarshal(raw, &records) != nil || len(records) != 2 || records[0].Notes == "" {
		t.Fatal("shared preference fields were lost")
	}
	bundle, err := instanceexport.Assemble(instanceexport.Selection{Scope: "settings", Sections: selected},
		instanceexport.Snapshot{Sections: map[string]json.RawMessage{selected[0]: raw}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range bundle.Manifest.Sections {
		if section.ID == selected[0] && section.SchemaVersion != 2 {
			t.Fatal("changed shared preference schema was not versioned")
		}
		if section.ID == "players.remember_settings" && (section.Status != "not_selected" || section.SchemaVersion != 1) {
			t.Fatal("unselected Players settings were exported")
		}
	}
}
