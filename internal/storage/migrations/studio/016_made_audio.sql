






CREATE TABLE made_audio (
    sha256 TEXT PRIMARY KEY CHECK (length(sha256) BETWEEN 1 AND 128),
    source_sha256 TEXT NOT NULL CHECK (length(source_sha256) = 64),
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 240),
    start_seconds REAL NOT NULL CHECK (start_seconds >= 0),
    end_seconds REAL NOT NULL CHECK (end_seconds >= start_seconds),
    tempo INTEGER NOT NULL CHECK (tempo BETWEEN 100 AND 125),
    made_at INTEGER NOT NULL CHECK (made_at >= 0)
) STRICT, WITHOUT ROWID;

PRAGMA user_version = 16;
