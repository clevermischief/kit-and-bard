-- Card revisions share immutable compressed metadata. History survives removal from the index.
CREATE TABLE card_snapshots (
    digest TEXT PRIMARY KEY CHECK(length(digest) = 64),
    compressed BLOB NOT NULL,
    raw_bytes INTEGER NOT NULL CHECK(raw_bytes BETWEEN 2 AND 2097152)
) STRICT;
CREATE TABLE card_revisions (
    card_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    digest TEXT NOT NULL REFERENCES card_snapshots(digest),
    source TEXT NOT NULL CHECK(source IN ('baseline','legacy','sync','studio','restore')),
    changed_at INTEGER NOT NULL,
    observed_at INTEGER NOT NULL,
    restored_from INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL,
    PRIMARY KEY(card_id, revision)
) STRICT;
CREATE INDEX card_revision_sync ON card_revisions(card_id) WHERE source = 'sync';
PRAGMA user_version = 14;
