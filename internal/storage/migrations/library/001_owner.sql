-- Prepared owner schema; normal runtime does not open this layout yet.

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
    current_member INTEGER NOT NULL DEFAULT 1 CHECK(current_member IN (0, 1))) STRICT;

CREATE TABLE library_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    synced_at INTEGER NOT NULL CHECK (synced_at >= 0)
) STRICT;

CREATE TABLE card_details (
    card_id TEXT PRIMARY KEY REFERENCES library_cards(card_id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    body TEXT NOT NULL CHECK (length(body) <= 2097152)
) STRICT;

CREATE TABLE card_annotations (
 card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
 tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
 pinned INTEGER NOT NULL CHECK (pinned IN (0,1)),
 notes TEXT NOT NULL CHECK (length(notes) <= 4000 AND length(CAST(notes AS BLOB)) <= 16000),
 revision INTEGER NOT NULL CHECK (revision > 0 AND revision <= 9007199254740991),
    visibility TEXT NOT NULL DEFAULT 'library'
 CHECK (visibility IN ('library','archived'))) STRICT;

CREATE TABLE card_relationship_state (id INTEGER PRIMARY KEY CHECK(id = 1), revision INTEGER NOT NULL CHECK(revision >= 0)) STRICT;

CREATE TABLE card_version_members (card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32), work_key TEXT NOT NULL CHECK(length(work_key) BETWEEN 1 AND 40)) STRICT;

CREATE INDEX card_version_work ON card_version_members(work_key);

CREATE TABLE card_series_settings (
 card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32),
 mode TEXT NOT NULL CHECK(mode IN ('provider','local','none')),
 title TEXT NOT NULL CHECK(length(title) <= 512),
 position INTEGER CHECK(position BETWEEN 1 AND 10000),
 CHECK((mode = 'local' AND length(trim(title)) > 0) OR (mode != 'local' AND title = '' AND position IS NULL))
) STRICT;

PRAGMA user_version = 1;
