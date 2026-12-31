-- Household relationships are independent of upstream library replacement.
CREATE TABLE card_relationship_state (id INTEGER PRIMARY KEY CHECK(id = 1), revision INTEGER NOT NULL CHECK(revision >= 0)) STRICT;
INSERT INTO card_relationship_state VALUES (1, 0);
CREATE TABLE card_version_members (card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32), work_key TEXT NOT NULL CHECK(length(work_key) BETWEEN 1 AND 40)) STRICT;
CREATE INDEX card_version_work ON card_version_members(work_key);
CREATE TABLE card_series_settings (
 card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32),
 mode TEXT NOT NULL CHECK(mode IN ('provider','local','none')),
 title TEXT NOT NULL CHECK(length(title) <= 512),
 position INTEGER CHECK(position BETWEEN 1 AND 10000),
 CHECK((mode = 'local' AND length(trim(title)) > 0) OR (mode != 'local' AND title = '' AND position IS NULL))
) STRICT;
PRAGMA user_version = 14;
