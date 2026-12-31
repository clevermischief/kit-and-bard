




ALTER TABLE myo_cards ADD COLUMN cover_url TEXT NOT NULL DEFAULT '' CHECK (length(cover_url) <= 2048);
ALTER TABLE myo_cards ADD COLUMN editable INTEGER NOT NULL DEFAULT 1 CHECK (editable IN (0, 1));

CREATE TABLE myo_tracks (
    card_id TEXT NOT NULL CHECK (length(card_id) BETWEEN 1 AND 32),
    position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 100000),
    chapter INTEGER NOT NULL CHECK (chapter BETWEEN 0 AND 100000),
    chapter_key TEXT NOT NULL CHECK (length(chapter_key) <= 128),
    chapter_title TEXT NOT NULL CHECK (length(chapter_title) <= 560),
    label TEXT NOT NULL CHECK (length(label) <= 200),
    track_key TEXT NOT NULL CHECK (length(track_key) <= 128),
    title TEXT NOT NULL CHECK (length(title) <= 560),
    kind TEXT NOT NULL CHECK (kind IN ('audio', 'stream')),
    sha256 TEXT NOT NULL CHECK (length(sha256) <= 128), -- '' for a stream
    stream_url TEXT NOT NULL CHECK (length(stream_url) <= 2048), -- '' for uploaded audio
    format TEXT NOT NULL CHECK (length(format) <= 16),
    channels TEXT NOT NULL CHECK (channels IN ('', 'mono', 'stereo')),
    duration REAL NOT NULL CHECK (duration >= 0),
    file_size INTEGER NOT NULL CHECK (file_size >= 0),
    icon TEXT NOT NULL CHECK (length(icon) <= 200), -- "yoto:#<mediaId>" or ''
    icon_url TEXT NOT NULL CHECK (length(icon_url) <= 2048),
    PRIMARY KEY (card_id, position)
) STRICT;

CREATE TABLE myo_card_versions (
    id INTEGER PRIMARY KEY,
    card_id TEXT NOT NULL CHECK (length(card_id) BETWEEN 1 AND 32),
    body TEXT NOT NULL CHECK (length(body) <= 2097152),
    saved_at INTEGER NOT NULL CHECK (saved_at >= 0)
) STRICT;
CREATE INDEX myo_card_versions_card ON myo_card_versions(card_id, id DESC);



DELETE FROM audio_refs WHERE source = 'card';
UPDATE myo_cards SET updated_at = 0;

PRAGMA user_version = 2;
