




CREATE TABLE icon_pixels (
    media_id TEXT PRIMARY KEY CHECK (length(media_id) BETWEEN 1 AND 128),
    hash TEXT NOT NULL CHECK (length(hash) IN (0, 64)),
    width INTEGER NOT NULL CHECK (width BETWEEN 0 AND 64),
    height INTEGER NOT NULL CHECK (height BETWEEN 0 AND 64),
    frames INTEGER NOT NULL CHECK (frames BETWEEN 0 AND 64),
    first_frame BLOB NOT NULL CHECK (length(first_frame) = width * height * 4),
    read_at INTEGER NOT NULL CHECK (read_at >= 0)
) STRICT;

PRAGMA user_version = 4;
