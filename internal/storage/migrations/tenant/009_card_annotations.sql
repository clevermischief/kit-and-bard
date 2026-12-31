-- Household annotations survive a temporary removal from the upstream library.
CREATE TABLE card_annotations (
 card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
 tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
 pinned INTEGER NOT NULL CHECK (pinned IN (0,1)),
 notes TEXT NOT NULL CHECK (length(notes) <= 4000 AND length(CAST(notes AS BLOB)) <= 16000),
 revision INTEGER NOT NULL CHECK (revision > 0 AND revision <= 9007199254740991)
) STRICT;
PRAGMA user_version = 9;
