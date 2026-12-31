




CREATE TABLE audio_refs (
    sha256 TEXT PRIMARY KEY CHECK (length(sha256) BETWEEN 1 AND 128),
    format TEXT NOT NULL CHECK (length(format) BETWEEN 1 AND 16),
    channels TEXT NOT NULL CHECK (channels IN ('', 'mono', 'stereo')),
    duration REAL NOT NULL CHECK (duration >= 0),
    file_size INTEGER NOT NULL CHECK (file_size >= 0),
    loudnorm INTEGER NOT NULL CHECK (loudnorm IN (0, 1)),
    title TEXT NOT NULL CHECK (length(title) <= 560),
    source TEXT NOT NULL CHECK (source IN ('upload', 'card')),
    source_card_id TEXT NOT NULL CHECK (length(source_card_id) <= 32),
    added_at INTEGER NOT NULL CHECK (added_at >= 0)
) STRICT;
CREATE INDEX audio_refs_added ON audio_refs(added_at DESC, sha256);


CREATE TABLE myo_drafts (
    id INTEGER PRIMARY KEY,
    revision INTEGER NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
    card_id TEXT NOT NULL CHECK (length(card_id) <= 32), -- '' for a new card
    body TEXT NOT NULL CHECK (length(body) <= 262144),
    created_at INTEGER NOT NULL CHECK (created_at >= 0),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0)
) STRICT;


CREATE TABLE myo_cards (
    card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
    title TEXT NOT NULL CHECK (length(title) <= 560),
    body TEXT NOT NULL CHECK (length(body) <= 2097152),
    made_here INTEGER NOT NULL CHECK (made_here IN (0, 1)),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0),
    indexed_at INTEGER NOT NULL CHECK (indexed_at >= 0)
) STRICT;

PRAGMA user_version = 1;
