




CREATE TABLE pixel_drawings (
    id INTEGER PRIMARY KEY,
    revision INTEGER NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
    name TEXT NOT NULL CHECK (length(name) <= 240),
    doc TEXT NOT NULL CHECK (length(doc) <= 65536),
    preview BLOB NOT NULL CHECK (length(preview) BETWEEN 4 AND 16384),
    created_at INTEGER NOT NULL CHECK (created_at >= 0),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0)
) STRICT;

PRAGMA user_version = 6;
