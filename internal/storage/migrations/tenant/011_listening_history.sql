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
CREATE INDEX history_time ON listening_history(started_at DESC, id DESC);
CREATE INDEX history_retention ON listening_history(ended_at);
PRAGMA user_version = 11;
