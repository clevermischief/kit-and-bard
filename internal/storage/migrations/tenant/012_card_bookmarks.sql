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
PRAGMA user_version = 12;
