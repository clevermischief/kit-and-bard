




CREATE TABLE studio_media (
    id INTEGER PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('audio', 'picture', 'cover')),
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 240),
    content_type TEXT NOT NULL CHECK (length(content_type) BETWEEN 3 AND 80),
    bytes INTEGER NOT NULL CHECK (bytes > 0),
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
    created_at INTEGER NOT NULL CHECK (created_at >= 0),
    used_at INTEGER NOT NULL CHECK (used_at >= 0),
    UNIQUE (kind, sha256)
) STRICT;

CREATE INDEX studio_media_sha ON studio_media (sha256);

CREATE TABLE studio_media_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    limit_bytes INTEGER NOT NULL CHECK (limit_bytes >= 0)
) STRICT;

PRAGMA user_version = 8;
