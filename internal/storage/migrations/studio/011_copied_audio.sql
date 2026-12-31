






CREATE TABLE copied_audio (
    id INTEGER PRIMARY KEY,
    connection_id INTEGER NOT NULL REFERENCES connected_services (id) ON DELETE CASCADE,
    item_id TEXT NOT NULL CHECK (length(item_id) BETWEEN 1 AND 128),
    piece_id TEXT NOT NULL CHECK (length(piece_id) BETWEEN 1 AND 128),
    etag TEXT NOT NULL CHECK (length(etag) BETWEEN 1 AND 200),
    loudnorm INTEGER NOT NULL CHECK (loudnorm IN (0, 1)),
    title TEXT NOT NULL CHECK (length(title) <= 560),
    parts TEXT NOT NULL CHECK (json_valid(parts) AND length(parts) <= 16384),
    start_seconds REAL NOT NULL CHECK (start_seconds >= 0),
    end_seconds REAL NOT NULL CHECK (end_seconds >= start_seconds),
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
    format TEXT NOT NULL CHECK (length(format) BETWEEN 1 AND 20),
    channels TEXT NOT NULL CHECK (length(channels) <= 10),
    duration REAL NOT NULL CHECK (duration >= 0),
    file_size INTEGER NOT NULL CHECK (file_size >= 0),
    copied_at INTEGER NOT NULL CHECK (copied_at >= 0),
    UNIQUE (connection_id, item_id, piece_id, etag, loudnorm)
) STRICT;

CREATE INDEX copied_audio_sha256 ON copied_audio (sha256, copied_at);
CREATE INDEX copied_audio_item ON copied_audio (connection_id, item_id);

PRAGMA user_version = 11;
