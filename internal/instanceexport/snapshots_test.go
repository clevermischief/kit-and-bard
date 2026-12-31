package instanceexport

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
)

type libraryOnlySource struct{ calls int }

func (s *libraryOnlySource) ExportCatalog() ExportCatalog { return OwnerCatalog(false) }

func (s *libraryOnlySource) ExportSnapshot(context.Context, []string, func() time.Time) (Snapshot, error) {
	s.calls++
	return Snapshot{StartedAt: 1000, CompletedAt: 1010, Consistency: OwnerConsistency,
		OwnerSnapshots: []OwnerSnapshot{{Owner: "shared", StartedAt: 1001, CompletedAt: 1009}},
		Sections:       map[string]json.RawMessage{"shared.library": json.RawMessage("[]")}}, nil
}

func TestUnavailableSelectionFailsBeforeSourceRead(t *testing.T) {
	source := &libraryOnlySource{}
	service := New(source, time.Now, "test")
	for _, id := range []string{"players.history", "players.remember_settings", "players.battery"} {
		if _, err := service.Export(t.Context(), Selection{Scope: "combined", Sections: []string{id}}); !errors.Is(err, ErrSelection) {
			t.Fatal(id, err)
		}
	}
	if source.calls != 0 {
		t.Fatal("unavailable selection accessed source")
	}
	raw, err := service.Export(t.Context(), Selection{Scope: "data", Sections: []string{"shared.library"}})
	var bundle Bundle
	if err != nil || json.Unmarshal(raw, &bundle) != nil || len(bundle.Manifest.Sections) != 2 || !reflect.DeepEqual(bundle.Manifest.EnabledModules, []string{"shared"}) {
		t.Fatal("manifest advertised unavailable owners", err)
	}
	catalog := service.Catalog()
	catalog.Sections[0].ID = "changed"
	if service.Catalog().Sections[0].ID == "changed" {
		t.Fatal("catalog mutation leaked into later requests")
	}
}

func TestIndependentSnapshotManifestRequiresExactlySelectedDependencies(t *testing.T) {
	selection := Selection{Scope: "data", Sections: []string{"players.history"}}
	snapshot := Snapshot{StartedAt: 1000, CompletedAt: 1010, Consistency: OwnerConsistency,
		Sections:       map[string]json.RawMessage{"players.history": json.RawMessage("[]")},
		OwnerSnapshots: []OwnerSnapshot{{Owner: "players", StartedAt: 1001, CompletedAt: 1008}, {Owner: "shared", StartedAt: 1002, CompletedAt: 1009}}}
	bundle, err := Assemble(selection, snapshot, "test")
	if err != nil || bundle.Manifest.Consistency != OwnerConsistency || len(bundle.Manifest.OwnerSnapshots) != 2 {
		t.Fatal("independent boundaries lost", err)
	}
	for _, boundaries := range [][]OwnerSnapshot{
		nil, snapshot.OwnerSnapshots[:1],
		{snapshot.OwnerSnapshots[0], snapshot.OwnerSnapshots[0]},
		{{Owner: "players", StartedAt: 999, CompletedAt: 1008}, snapshot.OwnerSnapshots[1]},
		{snapshot.OwnerSnapshots[0], {Owner: "shared", StartedAt: 1002, CompletedAt: 1011}},
		{snapshot.OwnerSnapshots[0], {Owner: "shared", StartedAt: 1003, CompletedAt: 1002}},
		{snapshot.OwnerSnapshots[0], {Owner: "account", StartedAt: 1002, CompletedAt: 1009}},
	} {
		invalid := snapshot
		invalid.OwnerSnapshots = boundaries
		if _, err := Assemble(selection, invalid, "test"); err == nil {
			t.Fatal("invalid owner snapshot accepted", boundaries)
		}
	}
	snapshot.Consistency = CombinedConsistency
	if _, err := Assemble(selection, snapshot, "test"); err == nil {
		t.Fatal("independent snapshots claimed combined atomicity")
	}
}

func TestLibraryOwnerSnapshotGoldenContract(t *testing.T) {
	raw, err := New(&libraryOnlySource{}, time.Now, "fixture").Export(t.Context(), Selection{Scope: "data", Sections: []string{"shared.library"}})
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/v1-library-owner-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if json.Unmarshal(raw, &got) != nil || json.Unmarshal(fixture, &want) != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("owner snapshot format drift")
	}
}
