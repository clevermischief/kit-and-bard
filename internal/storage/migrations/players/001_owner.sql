-- Prepared owner schema; normal runtime does not open this layout yet.

CREATE TABLE settings (
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    key TEXT NOT NULL CHECK (length(key) > 0),
    value TEXT NOT NULL CHECK (json_valid(value)),
    PRIMARY KEY (tenant_id, key)
) STRICT;

CREATE TABLE player_collection (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    revision INTEGER NOT NULL CHECK (revision >= 0)
) STRICT;

CREATE TABLE players (
    device_id TEXT PRIMARY KEY CHECK (length(device_id) BETWEEN 1 AND 128),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    name TEXT NOT NULL CHECK (length(name) <= 512),
    product_type TEXT NOT NULL CHECK (length(product_type) <= 512),
    alias TEXT NOT NULL DEFAULT '' CHECK (length(alias) <= 80),
    sort_order INTEGER NOT NULL CHECK (sort_order >= 0),
    hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    active INTEGER NOT NULL CHECK (active IN (0, 1)),
    last_card_id TEXT NOT NULL CHECK (length(last_card_id) <= 512),
    battery INTEGER CHECK (battery BETWEEN 0 AND 100),
    charging INTEGER CHECK (charging IN (0, 1)),
    volume INTEGER CHECK (volume BETWEEN 0 AND 100),
    observed_at INTEGER NOT NULL CHECK (observed_at BETWEEN 0 AND 8640000000000000),
    last_card_version_yoto TEXT NOT NULL DEFAULT '' CHECK (length(last_card_version_yoto) <= 128), shell_colour TEXT NOT NULL DEFAULT ''
    CHECK (shell_colour IN ('', 'sage', 'blue', 'orange', 'purple', 'pink', 'red', 'green', 'yellow', 'white', 'charcoal')), history_paused INTEGER NOT NULL DEFAULT 0 CHECK (history_paused IN (0, 1)), history_revision INTEGER NOT NULL DEFAULT 0 CHECK (history_revision >= 0)) STRICT;

CREATE TABLE card_titles (
    card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 512),
    version_yoto TEXT NOT NULL CHECK (length(version_yoto) <= 128),
    fetched_at INTEGER NOT NULL CHECK (fetched_at >= 0)
) STRICT;

CREATE TABLE listening_history (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    player_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('play', 'gap')),
    card_id TEXT NOT NULL,
    chapter_key TEXT NOT NULL,
    track_key TEXT NOT NULL,
    chapter_title TEXT NOT NULL,
    track_title TEXT NOT NULL,
    started_at INTEGER NOT NULL CHECK (started_at > 0),
    ended_at INTEGER NOT NULL CHECK (ended_at >= started_at),
    gap_open INTEGER NOT NULL CHECK (gap_open IN (0, 1))
) STRICT;

CREATE INDEX history_player_time ON listening_history(player_id, started_at DESC, id DESC);

CREATE INDEX history_retention ON listening_history(ended_at);

CREATE INDEX history_time ON listening_history(started_at DESC, id DESC);

CREATE TABLE bookmark_settings (
 card_id TEXT PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
 enabled INTEGER NOT NULL CHECK (enabled IN (0,1)),
 revision INTEGER NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
 enabled_at INTEGER NOT NULL
) STRICT;

CREATE TABLE bookmark_points (
 id TEXT PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
 card_id TEXT NOT NULL,
 player_id TEXT NOT NULL,
 chapter_key TEXT NOT NULL CHECK (length(chapter_key) BETWEEN 1 AND 128),
 track_key TEXT NOT NULL CHECK (length(track_key) BETWEEN 1 AND 128),
 chapter_title TEXT NOT NULL,
 track_title TEXT NOT NULL,
 position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 31536000),
 observed_at INTEGER NOT NULL CHECK (observed_at > 0)
) STRICT;

CREATE INDEX bookmark_card_time ON bookmark_points(card_id, observed_at DESC, id DESC);

CREATE TABLE battery_settings (
 id INTEGER PRIMARY KEY CHECK(id = 1),
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 retention_days INTEGER NOT NULL CHECK(retention_days BETWEEN 1 AND 3650),
 card_context INTEGER NOT NULL CHECK(card_context IN (0,1))
) STRICT;

CREATE TABLE battery_log (
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 player_id TEXT NOT NULL,
 session_id TEXT NOT NULL,
 at INTEGER NOT NULL CHECK(at > 0),
 battery INTEGER CHECK(battery BETWEEN 0 AND 100),
 charging INTEGER CHECK(charging IN (0,1)),
 volume INTEGER CHECK(volume BETWEEN 0 AND 100),
 battery_at INTEGER NOT NULL CHECK(battery_at >= 0),
 charging_at INTEGER NOT NULL CHECK(charging_at >= 0),
 volume_at INTEGER NOT NULL CHECK(volume_at >= 0),
 CHECK((battery IS NULL AND battery_at = 0) OR (battery IS NOT NULL AND battery_at > 0 AND battery_at <= at)),
 CHECK((charging IS NULL AND charging_at = 0) OR (charging IS NOT NULL AND charging_at > 0 AND charging_at <= at)),
 CHECK((volume IS NULL AND volume_at = 0) OR (volume IS NOT NULL AND volume_at > 0 AND volume_at <= at)),
 CHECK(battery IS NOT NULL OR charging IS NOT NULL),
 PRIMARY KEY(player_id,session_id,at)
) STRICT;

CREATE INDEX battery_log_time ON battery_log(at);

CREATE TABLE battery_context (
 player_id TEXT NOT NULL,
 session_id TEXT NOT NULL,
 at INTEGER NOT NULL,
 card_id TEXT NOT NULL CHECK(length(card_id) BETWEEN 1 AND 32),
 playback TEXT NOT NULL CHECK(playback IN ('playing','paused','stopped')),
 card_at INTEGER NOT NULL CHECK(card_at > 0 AND card_at <= at),
 playback_at INTEGER NOT NULL CHECK(playback_at > 0 AND playback_at <= at),
 PRIMARY KEY(player_id,session_id,at),
 FOREIGN KEY(player_id,session_id,at) REFERENCES battery_log(player_id,session_id,at) ON DELETE CASCADE
) STRICT;

CREATE INDEX battery_context_expiry ON battery_context(card_at,playback_at);

CREATE TABLE card_usage (card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32), tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'), played_at INTEGER NOT NULL CHECK(played_at >= 0)) STRICT;

PRAGMA user_version = 1;
