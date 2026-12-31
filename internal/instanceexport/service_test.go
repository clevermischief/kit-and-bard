package instanceexport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

type snapshotFunc func(context.Context, []string, func() time.Time) (Snapshot, error)

func (f snapshotFunc) ExportSnapshot(ctx context.Context, sections []string, now func() time.Time) (Snapshot, error) {
	return f(ctx, sections, now)
}

func TestSelectionRejectsInvalidScopeUnknownDuplicateAndMismatchedSections(t *testing.T) {
	for _, selection := range []Selection{
		{Scope: "all", Sections: []string{"players.history"}}, {Scope: "data"},
		{Scope: "data", Sections: []string{"players.preferences"}}, {Scope: "settings", Sections: []string{"players.history"}},
		{Scope: "combined", Sections: []string{"studio.projects"}}, {Scope: "combined", Sections: []string{"players.history", "players.history"}},
	} {
		if !errors.Is(selection.Validate(), ErrSelection) {
			t.Fatal(selection)
		}
	}
}

func TestExportVersionOneGoldenContract(t *testing.T) {
	source := snapshotFunc(func(context.Context, []string, func() time.Time) (Snapshot, error) {
		return Snapshot{StartedAt: 1800000000000, CompletedAt: 1800000000001, Sections: map[string]json.RawMessage{"players.history": json.RawMessage("[]")}}, nil
	})
	service := New(source, time.Now, "fixture")
	raw, err := service.Export(t.Context(), Selection{Scope: "data", Sections: []string{"players.history"}})
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/v1-empty-history-with-listening-totals.json")
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("version-one format drift; review compatibility and versioning")
	}
}

func TestOriginalVersionOneFixtureRemainsCompatibleWithSectionAdditions(t *testing.T) {
	for _, fixture := range []string{"testdata/v1-empty-history.json", "testdata/v1-empty-history-with-battery.json", "testdata/v1-empty-history-with-separated-preferences.json", "testdata/v1-empty-history-with-listeners.json", "testdata/v1-empty-history-with-jukeboxes.json", "testdata/v1-empty-history-with-api-keys.json", "testdata/v1-empty-history-with-connected-services.json"} {
		assertLegacyExportFixture(t, fixture)
	}
}

func assertLegacyExportFixture(t *testing.T, fixture string) {
	t.Helper()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var legacy Bundle
	if err := json.Unmarshal(raw, &legacy); err != nil {
		t.Fatal(err)
	}
	selection := Selection{Scope: legacy.Manifest.Scope}
	for _, section := range legacy.Manifest.Sections {
		if section.Status != "included" {
			continue
		}
		sum := sha256.Sum256(legacy.Sections[section.ID])
		if hex.EncodeToString(sum[:]) != section.SHA256 {
			t.Fatal("legacy checksum changed")
		}
		selection.Sections = append(selection.Sections, section.ID)
	}
	current, err := Assemble(selection, Snapshot{Sections: legacy.Sections}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(current.Sections["players.history"], legacy.Sections["players.history"]) {
		t.Fatal("section addition changed existing records")
	}
}

func TestExportOmitsUnselectedSourceSectionsAndRejectsOversizedRows(t *testing.T) {
	selection := Selection{Scope: "data", Sections: []string{"players.history"}}
	snapshot := Snapshot{Sections: map[string]json.RawMessage{"players.history": json.RawMessage(`[ {"title":"<&>"} ]`), "unselected-secret": json.RawMessage(`["private"]`)}}
	bundle, err := Assemble(selection, snapshot, "dev")
	if err != nil || len(bundle.Sections) != 1 || string(bundle.Sections["players.history"]) != `[{"title":"<&>"}]` {
		t.Fatal(bundle, err)
	}
	tooMany := json.RawMessage("[" + strings.Repeat("{},", MaxRows) + "{}]")
	if _, err := validateArray(tooMany); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	snapshot.Sections["players.history"] = json.RawMessage("[\"" + strings.Repeat("x", MaxBytes) + "\"]")
	if _, err := Assemble(selection, snapshot, "dev"); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

func TestExportAdmissionCancellationAndFailureRelease(t *testing.T) {
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	source := snapshotFunc(func(ctx context.Context, _ []string, _ func() time.Time) (Snapshot, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		case <-release:
			return Snapshot{}, errors.New("private-source-error")
		}
	})
	service := New(source, time.Now, "dev")
	selection := Selection{Scope: "data", Sections: []string{"players.history"}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { _, err := service.Export(ctx, selection); done <- err }()
	<-entered
	if _, err := service.Export(t.Context(), selection); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(service.active) != 0 {
		t.Fatal("admission slot leaked")
	}
	if _, err := service.Export(ctx, selection); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := validateArray(bytes.Repeat([]byte(" "), 5)); err == nil {
		t.Fatal("invalid section accepted")
	}
}

func (f snapshotFunc) ExportCatalog() ExportCatalog { return Catalog() }
