


CREATE TABLE icon_names (
    media_id TEXT PRIMARY KEY CHECK (length(media_id) BETWEEN 1 AND 128),
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 240),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0)
) STRICT;

PRAGMA user_version = 5;
