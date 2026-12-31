// Package instanceexport defines the portable logical export format. It has no
// player runtime, account credentials, deployment configuration or filesystem access.
package instanceexport

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const Format = "kit-and-bard.instance-export"
const FormatVersion = 1
const MaxBytes = 16 << 20
const MaxRows = 100000

var ErrSelection = errors.New("invalid export selection")
var ErrTooLarge = errors.New("export exceeds limits")
var ErrBusy = errors.New("export already running")

type Selection struct {
	Scope    string   `json:"scope"`
	Sections []string `json:"sections"`
}

type ExportSection struct {
	ID     string `json:"id"`
	Module string `json:"module"`
	Kind   string `json:"kind"`
}

type ExportCatalog struct {
	FormatVersion  int             `json:"format_version"`
	EnabledModules []string        `json:"enabled_modules"`
	Sections       []ExportSection `json:"sections"`
}

// Current composition is shared + Players. Studio adds its own exporter when
// implemented; it must never gain access to household telemetry through this API.
func Catalog() ExportCatalog {
	return ExportCatalog{FormatVersion: FormatVersion, EnabledModules: []string{"shared", "players"}, Sections: []ExportSection{
		{ID: "players.settings", Module: "players", Kind: "settings"},
		{ID: "shared.card_preferences", Module: "shared", Kind: "settings"},
		{ID: "players.remember_settings", Module: "players", Kind: "settings"},
		{ID: "players.preferences", Module: "players", Kind: "settings"},
		{ID: "players.diagnostics", Module: "players", Kind: "settings"},
		{ID: "shared.library", Module: "shared", Kind: "data"},
		{ID: "players.history", Module: "players", Kind: "data"},
		{ID: "players.bookmarks", Module: "players", Kind: "data"},
		{ID: "players.battery_settings", Module: "players", Kind: "settings"},
		{ID: "players.battery", Module: "players", Kind: "data"},
		{ID: "players.listeners", Module: "players", Kind: "settings"},
		{ID: "players.card_ratings", Module: "players", Kind: "settings"},
		{ID: "players.api_keys", Module: "players", Kind: "settings"},
		{ID: "players.listening_days", Module: "players", Kind: "data"},
		{ID: "players.listening_finishes", Module: "players", Kind: "data"},
	}}
}

func (s Selection) Validate() error {
	return s.ValidateAgainst(Catalog())
}

func (s Selection) ValidateAgainst(catalog ExportCatalog) error {
	if !slices.Contains([]string{"settings", "data", "combined"}, s.Scope) || len(s.Sections) == 0 || len(s.Sections) > len(catalog.Sections) {
		return ErrSelection
	}
	seen := make(map[string]bool)
	for _, id := range s.Sections {
		i := slices.IndexFunc(catalog.Sections, func(section ExportSection) bool { return section.ID == id })
		if i < 0 || seen[id] {
			return ErrSelection
		}
		if s.Scope != "combined" && catalog.Sections[i].Kind != s.Scope {
			return ErrSelection
		}
		seen[id] = true
	}
	return nil
}

type ExportSectionManifest struct {
	ID            string `json:"id"`
	Module        string `json:"module"`
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schema_version"`
	Status        string `json:"status"`
	Rows          int    `json:"rows"`
	Bytes         int    `json:"bytes"`
	SHA256        string `json:"sha256"`
}

type ExportManifest struct {
	Format              string                  `json:"format"`
	FormatVersion       int                     `json:"format_version"`
	AppVersion          string                  `json:"app_version"`
	Edition             string                  `json:"edition"`
	Household           string                  `json:"household"`
	Scope               string                  `json:"scope"`
	EnabledModules      []string                `json:"enabled_modules"`
	SnapshotStartedAt   int64                   `json:"snapshot_started_at"`
	SnapshotCompletedAt int64                   `json:"snapshot_completed_at"`
	Consistency         string                  `json:"consistency"`
	OwnerSnapshots      []OwnerSnapshot         `json:"owner_snapshots,omitempty"`
	Sections            []ExportSectionManifest `json:"sections"`
	Omissions           []string                `json:"omissions"`
}

type Bundle struct {
	Manifest ExportManifest             `json:"manifest"`
	Sections map[string]json.RawMessage `json:"sections"`
}

type Snapshot struct {
	StartedAt      int64
	CompletedAt    int64
	Sections       map[string]json.RawMessage
	Consistency    string
	OwnerSnapshots []OwnerSnapshot
}

// SectionSchema versions fields independently of the stable version-one envelope.
func SectionSchema(id string) int {
	if id == "shared.card_preferences" || id == "players.history" {
		return 2
	}
	return 1
}

// OwnerSnapshot describes one pinned owner transaction, without a cross-store
// atomicity claim. Only owners needed by the selected sections are included.
type OwnerSnapshot struct {
	Owner       string `json:"owner"`
	StartedAt   int64  `json:"started_at"`
	CompletedAt int64  `json:"completed_at"`
}

const CombinedConsistency = "single-household-sqlite-read-transaction"
const OwnerConsistency = "independent-owner-sqlite-read-transactions"

// OwnerCatalog advertises only exporters actually supplied by the composition.
// Players exports enrich card identities through the required library reader.
func OwnerCatalog(players bool) ExportCatalog {
	catalog := Catalog()
	if players {
		return catalog
	}
	catalog.EnabledModules = []string{"shared"}
	catalog.Sections = slices.DeleteFunc(catalog.Sections, func(section ExportSection) bool { return section.Module != "shared" })
	return catalog
}

// NeedsLibrary includes metadata dependencies even if no shared section is selected.
func NeedsLibrary(sections []string) bool {
	for _, id := range sections {
		if id == "shared.library" || id == "shared.card_preferences" || id == "players.history" || id == "players.bookmarks" || id == "players.remember_settings" {
			return true
		}
	}
	return false
}

func NeedsPlayers(sections []string) bool {
	return slices.ContainsFunc(sections, func(id string) bool { return strings.HasPrefix(id, "players.") })
}
