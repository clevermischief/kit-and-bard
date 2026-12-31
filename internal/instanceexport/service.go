package instanceexport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type Source interface {
	ExportCatalog() ExportCatalog
	ExportSnapshot(context.Context, []string, func() time.Time) (Snapshot, error)
}

type Service struct {
	source  Source
	now     func() time.Time
	version string
	active  chan struct{}
}

func New(source Source, now func() time.Time, version string) *Service {
	return &Service{source: source, now: now, version: version, active: make(chan struct{}, 1)}
}

// Export holds one admission slot through serialization. No export files or
// detached workers are created. Cancellation is checked before returning bytes.
func (s *Service) Export(ctx context.Context, selection Selection) ([]byte, error) {
	catalog := s.Catalog()
	if err := selection.ValidateAgainst(catalog); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.active <- struct{}{}:
		defer func() { <-s.active }()
	default:
		return nil, ErrBusy
	}
	snapshot, err := s.source.ExportSnapshot(ctx, selection.Sections, s.now)
	if err != nil {
		return nil, err
	}
	bundle, err := assemble(selection, snapshot, s.version, catalog)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(bundle); err != nil {
		return nil, err
	}
	raw := output.Bytes()
	if len(raw) > MaxBytes {
		return nil, ErrTooLarge
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return raw, nil
}

// Assemble preserves each compact section byte-for-byte for checksum verification.
// Section schemas own their external card/player references; they do not require
// an unselected settings/library section to interpret observations.
func Assemble(selection Selection, snapshot Snapshot, version string) (Bundle, error) {
	return assemble(selection, snapshot, version, Catalog())
}

func assemble(selection Selection, snapshot Snapshot, version string, catalog ExportCatalog) (Bundle, error) {
	if err := selection.ValidateAgainst(catalog); err != nil {
		return Bundle{}, err
	}
	manifest := ExportManifest{Format: Format, FormatVersion: FormatVersion, AppVersion: version, Edition: "community", Household: "default",
		Scope: selection.Scope, EnabledModules: catalog.EnabledModules, Consistency: snapshot.Consistency, OwnerSnapshots: snapshot.OwnerSnapshots,
		SnapshotStartedAt: snapshot.StartedAt, SnapshotCompletedAt: snapshot.CompletedAt,
		Sections: make([]ExportSectionManifest, 0), Omissions: []string{
			"hidden-and-inactive-players-in-all-sections", "removed-library-card-preferences", "credentials-sessions-and-keys",
			"deployment-and-security-environment", "unknown-settings", "raw-databases-config-snapshots-and-undo-journals",
			"audio-artwork-and-provider-urls", "cached-card-bodies-and-last-played-metadata", "browser-local-preferences",
			"unimplemented-studio-and-routines", "unsaved-and-not-yet-flushed-observations", "battery-card-and-playback-context",
			"connected-services-addresses-and-keys", // The export carries no connected service; one is connected again by hand
		}}
	if manifest.Consistency == "" {
		manifest.Consistency = CombinedConsistency
	}
	if err := validateSnapshotManifest(manifest, selection); err != nil {
		return Bundle{}, err
	}
	sections := make(map[string]json.RawMessage)
	total := 0
	for _, definition := range catalog.Sections {
		entry := ExportSectionManifest{ID: definition.ID, Module: definition.Module, Kind: definition.Kind, SchemaVersion: SectionSchema(definition.ID), Status: "not_selected"}
		if !slices.Contains(selection.Sections, definition.ID) {
			manifest.Sections = append(manifest.Sections, entry)
			continue
		}
		raw, err := includedSection(snapshot.Sections[definition.ID], &entry)
		if err != nil {
			return Bundle{}, err
		}
		total += len(raw)
		if total > MaxBytes {
			return Bundle{}, ErrTooLarge
		}
		sections[definition.ID] = raw
		manifest.Sections = append(manifest.Sections, entry)
	}
	return Bundle{Manifest: manifest, Sections: sections}, nil
}

func includedSection(raw json.RawMessage, entry *ExportSectionManifest) (json.RawMessage, error) {
	if len(raw) > MaxBytes {
		return nil, ErrTooLarge
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, errors.New("invalid export section")
	}
	raw = compact.Bytes()
	rows, err := validateArray(raw)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	entry.Status, entry.Rows, entry.Bytes, entry.SHA256 = "included", rows, len(raw), hex.EncodeToString(sum[:])
	return raw, nil
}

func validateArray(raw json.RawMessage) (int, error) {
	if len(raw) > MaxBytes {
		return 0, ErrTooLarge
	}
	if len(raw) < 2 || raw[0] != '[' || !json.Valid(raw) {
		return 0, errors.New("invalid export section")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return 0, err
	}
	if len(rows) > MaxRows {
		return 0, ErrTooLarge
	}
	return len(rows), nil
}

// Catalog is supplied by the same capability that services export requests.
func (s *Service) Catalog() ExportCatalog { return s.source.ExportCatalog() }
