CREATE TABLE battery_settings (
 id INTEGER PRIMARY KEY CHECK(id = 1),
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 retention_days INTEGER NOT NULL CHECK(retention_days BETWEEN 1 AND 3650),
 card_context INTEGER NOT NULL CHECK(card_context IN (0,1))
) STRICT;
INSERT INTO battery_settings VALUES (1,'default',1,1,365,0);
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
PRAGMA user_version = 15;
