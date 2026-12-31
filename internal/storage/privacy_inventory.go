package storage

// PrivacyScope distinguishes local installation foundation state (kept across a
// Yoto-data reset) from household/Yoto data (cleared by a reset).
type PrivacyScope string

const (
	ScopeFoundation PrivacyScope = "foundation"
	ScopeHousehold  PrivacyScope = "household"
)

// ResetMode specifies how a table or path is handled during a Yoto-data reset.
type ResetMode string

const (
	ResetKeep      ResetMode = "keep"
	ResetClear     ResetMode = "clear"
	ResetSingleton ResetMode = "reset_singleton"
)

// PrivacyTableEntry declares the privacy category and reset rule for one SQLite table.
// Every table in every owner schema must appear here; TestPrivacyInventoryCoversEveryDeclaredTable
// fails if a migration adds a table without a privacy and reset entry.
type PrivacyTableEntry struct {
	Table    string
	Owner    string
	Category string
	Scope    PrivacyScope
	Reset    ResetMode
}

// PrivacyPathEntry declares the privacy category and reset rule for one top-level
// file or folder under DATA_DIR.
type PrivacyPathEntry struct {
	Path     string
	Category string
	Scope    PrivacyScope
	Reset    ResetMode
}

// PrivacyTableInventory returns the authoritative table inventory across all stores.
// Delete order within each owner is child-before-parent where foreign keys apply.
func PrivacyTableInventory() []PrivacyTableEntry {
	return []PrivacyTableEntry{
		// Foundation store (kept across Yoto-data reset).
		{Table: "users", Owner: "foundation", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Table: "sessions", Owner: "foundation", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Table: "checkin_settings", Owner: "foundation", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Table: "oauth_settings", Owner: "foundation", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},

		// Account store (reset returns grants to not_linked).
		{Table: "yoto_accounts", Owner: "account", Category: "accounts", Scope: ScopeHousehold, Reset: ResetSingleton},

		// Library store.
		{Table: "card_details", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_photos", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_annotations", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_version_members", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_series_settings", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "library_cards", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "library_state", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetSingleton},
		{Table: "card_relationship_state", Owner: "library", Category: "library", Scope: ScopeHousehold, Reset: ResetSingleton},

		// Players store.
		{Table: "history_listener_links", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "history_listeners", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "history_play_sends", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listening_history", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listening_days", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listening_finishes", Owner: "players", Category: "history", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "battery_context", Owner: "players", Category: "battery", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "battery_log", Owner: "players", Category: "battery", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "battery_settings", Owner: "players", Category: "battery", Scope: ScopeHousehold, Reset: ResetSingleton},
		{Table: "bookmark_points", Owner: "players", Category: "bookmarks", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "bookmark_settings", Owner: "players", Category: "bookmarks", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listener_players", Owner: "players", Category: "listeners", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listener_favourites", Owner: "players", Category: "listeners", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_ratings", Owner: "players", Category: "listeners", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "listener_profiles", Owner: "players", Category: "listeners", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "routine_players", Owner: "players", Category: "routines", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "routine_runs", Owner: "players", Category: "routines", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "routines", Owner: "players", Category: "routines", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "api_key_players", Owner: "players", Category: "jukeboxes", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "api_key_cards", Owner: "players", Category: "jukeboxes", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "api_keys", Owner: "players", Category: "jukeboxes", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "command_log", Owner: "players", Category: "commands", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "notify_channels", Owner: "players", Category: "alerts", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_titles", Owner: "players", Category: "players", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_usage", Owner: "players", Category: "players", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "players", Owner: "players", Category: "players", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "player_collection", Owner: "players", Category: "players", Scope: ScopeHousehold, Reset: ResetSingleton},
		{Table: "settings", Owner: "players", Category: "settings", Scope: ScopeHousehold, Reset: ResetClear},

		// Studio store.
		{Table: "listening_reports", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "service_report_settings", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "copied_audio", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "made_audio", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "connected_services", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "cover_pictures", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "covers", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "cover_series", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_revisions", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "card_snapshots", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "myo_tracks", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "myo_card_versions", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "myo_cards", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "myo_drafts", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "audio_refs", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "icon_pixels", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "icon_names", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "icon_catalog_reads", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "icon_catalog", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "pixel_drawings", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "studio_media", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Table: "studio_media_settings", Owner: "studio", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
	}
}

// PrivacyPathInventory lists every top-level file and folder under DATA_DIR and
// whether a Yoto-data reset keeps or clears it.
func PrivacyPathInventory() []PrivacyPathEntry {
	return []PrivacyPathEntry{
		{Path: ".instance.lock", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "master.key", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "active-layout.json", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "local-layout.json", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "restored-from-plain-backup", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "reset-pending.json", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "catalog.db", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "tenants", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "cutover", Category: "foundation", Scope: ScopeFoundation, Reset: ResetKeep},
		{Path: "artwork", Category: "covers", Scope: ScopeHousehold, Reset: ResetClear},
		{Path: "config-snapshots", Category: "hardware_snapshots", Scope: ScopeHousehold, Reset: ResetClear},
		{Path: "studio-media", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Path: "copy-spool", Category: "studio", Scope: ScopeHousehold, Reset: ResetClear},
		{Path: "backups", Category: "backups", Scope: ScopeHousehold, Reset: ResetClear},
	}
}
