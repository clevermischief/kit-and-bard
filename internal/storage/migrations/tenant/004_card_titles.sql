ALTER TABLE players ADD COLUMN last_card_version_yoto TEXT NOT NULL DEFAULT '' CHECK (length(last_card_version_yoto) <= 128);

-- Observed titles may be MYO or otherwise personal; none enter catalog.db.
CREATE TABLE card_titles (
    card_id TEXT PRIMARY KEY CHECK (length(card_id) BETWEEN 1 AND 32),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 512),
    version_yoto TEXT NOT NULL CHECK (length(version_yoto) <= 128),
    fetched_at INTEGER NOT NULL CHECK (fetched_at >= 0)
) STRICT;
PRAGMA user_version = 4;
