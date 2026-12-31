




CREATE TABLE pixel_drawings_next (
    id INTEGER PRIMARY KEY,
    revision INTEGER NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
    name TEXT NOT NULL CHECK (length(name) <= 240),
    kind TEXT NOT NULL CHECK (kind IN ('still', 'moving')),
    doc TEXT NOT NULL CHECK (length(doc) <= 393216),
    preview BLOB NOT NULL CHECK (length(preview) BETWEEN 4 AND 16384),
    created_at INTEGER NOT NULL CHECK (created_at >= 0),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0)
) STRICT;
INSERT INTO pixel_drawings_next (id, revision, name, kind, doc, preview, created_at, updated_at)
SELECT id, revision, name, 'still', doc, preview, created_at, updated_at FROM pixel_drawings;
DROP TABLE pixel_drawings;
ALTER TABLE pixel_drawings_next RENAME TO pixel_drawings;

PRAGMA user_version = 7;
