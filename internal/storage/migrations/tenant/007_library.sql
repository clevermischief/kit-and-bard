-- Household library metadata (including MYO) never belongs in catalog.db.
CREATE TABLE library_cards (
    card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 512),
    cover_url TEXT NOT NULL CHECK (length(cover_url) <= 2048),
    author TEXT NOT NULL CHECK (length(author) <= 2048),
    series TEXT NOT NULL CHECK (length(series) <= 1024),
    description TEXT NOT NULL CHECK (length(description) <= 16000),
    kind TEXT NOT NULL CHECK (kind IN ('official', 'myo', 'other')),
    duration INTEGER CHECK (duration >= 0),
    added_at INTEGER CHECK (added_at >= 0),
    changed_at INTEGER CHECK (changed_at >= 0),
    played_at INTEGER CHECK (played_at >= 0)
) STRICT;
CREATE TABLE library_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    synced_at INTEGER NOT NULL CHECK (synced_at >= 0)
) STRICT;
INSERT INTO library_state VALUES (1, 0);
PRAGMA user_version = 7;
